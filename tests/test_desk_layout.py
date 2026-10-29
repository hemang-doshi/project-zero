"""Pixel-level checks use the actual firmware renderer, not a mock layout."""
import base64,json,os,subprocess,tempfile,unittest
from pathlib import Path
ROOT=Path(__file__).resolve().parents[1]
class DeskLayout(unittest.TestCase):
 @classmethod
 def setUpClass(cls):
  cls.tmp=tempfile.TemporaryDirectory();cls.binary=Path(cls.tmp.name)/'preview'
  source=os.environ.get('ZERO_DISPLAY_SOURCE','nodes/esp32-desk/main/display.c')
  subprocess.run(['cc','-std=c11','-DZERO_DISPLAY_PREVIEW','-I','nodes/esp32-desk/main','-I','.runtime/toolchains/esp-idf/components/json/cJSON','tools/desk-preview.c',source,'nodes/esp32-desk/main/desk_protocol.c','.runtime/toolchains/esp-idf/components/json/cJSON/cJSON.c','-o',str(cls.binary)],cwd=ROOT,check=True)
 @classmethod
 def tearDownClass(cls):cls.tmp.cleanup()
 def render(self,**extra):
  view={'project':'Project Zero','state':'PAUSED','track':'Jaded','artist':'Drake','media':'playing','artwork_rgb565':base64.b64encode(bytes([248,0])*1024).decode()};view.update(extra)
  raw=subprocess.check_output([str(self.binary)],input=json.dumps(view).encode()).split(b'\n',3)[3]
  return lambda x,y:raw[(y*128+x)*3:(y*128+x)*3+3]
 def test_artwork_is_centered_and_text_is_left(self):
  pixel=self.render()
  self.assertTrue(all(pixel(x,y)==b'\xff\x00\x00' for x in range(48,80) for y in range(85,117)))
  self.assertTrue(any(pixel(x,86)==b'\xff\xff\xff' for x in range(4,45)))
 def test_header_has_ink_in_every_glyph_row(self):
  pixel=self.render()
  for y in range(7,14):self.assertTrue(any(pixel(x,y)==b'\xff\xff\xff' for x in range(6,78)),f'blank header row {y}')
 def test_footer_reads_agent_not_codex(self):
  footer=self.render(agent='IDLE');reference=self.render(track='AGENT I')
  def ink(pixel,x0,y0):
   region=[[pixel(x0+x,y0+y) for x in range(42)] for y in range(8)];flat=[c for r in region for c in r];background=max(set(flat),key=flat.count)
   return [[c!=background for c in r] for r in region]
  self.assertTrue(any(any(r) for r in ink(footer,6,139)))
  self.assertEqual(ink(footer,6,139),ink(reference,4,86))
if __name__=='__main__':unittest.main()
