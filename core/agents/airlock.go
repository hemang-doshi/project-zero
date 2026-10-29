package agents

import (
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// ScanHit is one sensitive span. Start and End are UTF-16 code-unit offsets so
// results match the TypeScript scanner (proto/fixtures/airlock-cases.json).
type ScanHit struct {
	Category   string `json:"category"`
	DetectorID string `json:"detectorId"`
	Confidence string `json:"confidence"`
	Start      int    `json:"start"`
	End        int    `json:"end"`
}

// ScanResult State is "clear", "held" or "blocked". Hits is never nil.
type ScanResult struct {
	State  string    `json:"state"`
	Hits   []ScanHit `json:"hits"`
	Reason string    `json:"reason,omitempty"`
}

const (
	maxPromptBytes = 1 << 20
	maxAirlockHits = 20
	pemBodyMax     = 8192 // UTF-16 units, as in the TS {0,8192}? quantifier
)

// jsSpace is JavaScript's \s (RE2's \s is ASCII-only and lacks \v).
const jsSpace = `\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`

var (
	pemBeginRe = regexp.MustCompile(`-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----`)
	pemEndRe   = regexp.MustCompile(`-----END (?:RSA |EC |OPENSSH )?PRIVATE KEY-----`)
	tokenRe    = regexp.MustCompile(`\b(?:sk-[A-Za-z0-9_-]{20,}|gh[pousr]_[A-Za-z0-9]{20,}|AKIA[0-9A-Z]{16})\b`)
	secretRe   = regexp.MustCompile(`(?i)\b(?:password|passwd|api[_-]?key|secret[_-]?key|access[_-]?token)[` + jsSpace + `]*[:=][` + jsSpace + `]*["']?([^` + jsSpace + `"';,]{4,})`)
	placeholRe = regexp.MustCompile(`(?i)^(?:inputValue|passwordValue|secretValue|your[_-]?\w+|<[^>]+>)$`)
	bearerRe   = regexp.MustCompile(`(?i)\bBearer[` + jsSpace + `]+([A-Za-z0-9._~-]{16,})\b`)
	cardRe     = regexp.MustCompile(`(?:\d[ -]?){13,19}`)
	cardCtxRe  = regexp.MustCompile(`(?:card|credit|debit|visa|mastercard|amex|payment|pan)\b`)
	emailRe    = regexp.MustCompile(`(?i)\b[A-Z0-9._%+-]+@[A-Z0-9.-]+\.[A-Z]{2,}\b`)
	phoneRe    = regexp.MustCompile(`(?i)\b(?:phone|mobile|contact|tel)[` + jsSpace + `]*[:=]?[` + jsSpace + `]*(\+?\d[\d ()-]{8,18}\d)`)
	accountRe  = regexp.MustCompile(`(?i)\b(?:account|iban|routing|ssn|tax[_ -]?id)[` + jsSpace + `]*(?:number|no\.?|#|[:=])[:=]?[` + jsSpace + `]*([A-Z0-9 -]{8,34})`)
)

func luhn(digits string) bool {
	sum, double := 0, false
	for i := len(digits) - 1; i >= 0; i-- {
		v := int(digits[i] - '0')
		if double {
			v *= 2
			if v > 9 {
				v -= 9
			}
		}
		sum += v
		double = !double
	}
	return sum%10 == 0
}

// utf16Offsets maps byte offsets to UTF-16 code-unit offsets; nil means the
// text is ASCII and offsets are identical.
func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n++
		if r >= 0x10000 {
			n++
		}
	}
	return n
}

func utf16Offsets(text string) []int {
	ascii := true
	for i := 0; i < len(text); i++ {
		if text[i] >= utf8.RuneSelf {
			ascii = false
			break
		}
	}
	if ascii {
		return nil
	}
	m := make([]int, len(text)+1)
	units := 0
	for i, r := range text {
		for j := 0; j < utf8.RuneLen(r); j++ { // text is valid UTF-8 here
			m[i+j] = units
		}
		if r >= 0x10000 {
			units += 2
		} else {
			units++
		}
	}
	m[len(text)] = units
	return m
}

// lastUnits returns up to n UTF-16 units of text preceding byte offset end,
// dropping a rune that would straddle the boundary.
func lastUnits(text string, end, n int) string {
	start, units := end, 0
	for start > 0 {
		r, w := utf8.DecodeLastRuneInString(text[:start])
		u := 1
		if r >= 0x10000 {
			u = 2
		}
		if units+u > n {
			break
		}
		units += u
		start -= w
	}
	return text[start:end]
}

type rawHit struct {
	category, id, confidence string
	start, end               int // byte offsets
}

// ScanPrompt ports apps/desktop/src/main/airlock-scanner.ts. Differences:
// the size limit is 1 MiB; invalid UTF-8 is blocked as invalid-input; the PEM
// detector is coded by hand because RE2 caps repetition at 1000; and RE2's
// case folding also equates U+017F and U+212A with s and k under (?i), so Go
// can hold a few exotic spellings the TS scanner would not. Quantifier counts
// are runes in RE2 but UTF-16 units in JS, so the secret-assignment minimum is
// re-checked in units after matching.
func ScanPrompt(text string) ScanResult {
	if len(text) > maxPromptBytes {
		return ScanResult{State: "blocked", Hits: []ScanHit{}, Reason: "too-large"}
	}
	if !utf8.ValidString(text) {
		return ScanResult{State: "blocked", Hits: []ScanHit{}, Reason: "invalid-input"}
	}
	var hits []rawHit
	add := func(category, id string, start, end int, confidence string) {
		if len(hits) >= maxAirlockHits {
			return
		}
		for _, h := range hits {
			if start < h.end && end > h.start {
				return
			}
		}
		hits = append(hits, rawHit{category, id, confidence, start, end})
	}

	m16 := utf16Offsets(text)
	off := func(b int) int {
		if m16 == nil {
			return b
		}
		return m16[b]
	}

	// pem-private-key: BEGIN, then the nearest END within pemBodyMax units.
	ends := pemEndRe.FindAllStringIndex(text, -1)
	cursor := 0
	for _, b := range pemBeginRe.FindAllStringIndex(text, -1) {
		if b[0] < cursor {
			continue
		}
		i := sort.Search(len(ends), func(i int) bool { return ends[i][0] >= b[1] })
		if i == len(ends) {
			continue
		}
		e := ends[i]
		if off(e[0])-off(b[1]) > pemBodyMax {
			continue
		}
		add("private-key", "pem-private-key", b[0], e[1], "high")
		cursor = e[1]
	}

	for _, m := range tokenRe.FindAllStringIndex(text, -1) {
		add("credential", "known-token-prefix", m[0], m[1], "high")
	}
	for _, m := range secretRe.FindAllStringSubmatchIndex(text, -1) {
		// {4,} is the fewest runes that can reach 8 UTF-16 units; enforce 8 units here.
		if utf16Len(text[m[2]:m[3]]) < 8 || placeholRe.MatchString(text[m[2]:m[3]]) {
			continue
		}
		add("credential", "secret-assignment", m[2], m[3], "high")
	}
	for _, m := range bearerRe.FindAllStringSubmatchIndex(text, -1) {
		add("credential", "bearer-token", m[2], m[3], "high")
	}
	for _, m := range cardRe.FindAllStringIndex(text, -1) {
		var sb strings.Builder
		for _, c := range []byte(text[m[0]:m[1]]) {
			if c >= '0' && c <= '9' {
				sb.WriteByte(c)
			}
		}
		digits := sb.String()
		if len(digits) < 13 || len(digits) > 19 || !luhn(digits) {
			continue
		}
		before := strings.ToLower(lastUnits(text, m[0], 40))
		if !cardCtxRe.MatchString(before) {
			continue
		}
		add("payment-card", "contextual-luhn-card", m[0], m[1], "medium")
	}
	for _, m := range emailRe.FindAllStringIndex(text, -1) {
		add("personal-contact", "email-address", m[0], m[1], "medium")
	}
	for _, m := range phoneRe.FindAllStringSubmatchIndex(text, -1) {
		digits := 0
		for _, c := range []byte(text[m[2]:m[3]]) {
			if c >= '0' && c <= '9' {
				digits++
			}
		}
		if digits < 10 || digits > 15 {
			continue
		}
		add("personal-contact", "contextual-phone", m[2], m[3], "medium")
	}
	for _, m := range accountRe.FindAllStringSubmatchIndex(text, -1) {
		value := strings.TrimRight(text[m[2]:m[3]], " ")
		alnum := 0
		for _, c := range []byte(value) {
			if c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' {
				alnum++
			}
		}
		if alnum < 8 {
			continue
		}
		add("financial-id", "contextual-account-id", m[2], m[2]+len(value), "medium")
	}

	if len(hits) == 0 {
		return ScanResult{State: "clear", Hits: []ScanHit{}}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].start < hits[j].start })
	out := make([]ScanHit, len(hits))
	for i, h := range hits {
		out[i] = ScanHit{h.category, h.id, h.confidence, off(h.start), off(h.end)}
	}
	return ScanResult{State: "held", Hits: out}
}
