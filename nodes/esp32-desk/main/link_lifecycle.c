#include "link_lifecycle.h"
#include <stdio.h>
#include <string.h>

void zero_link_request_reconnect(zero_link_lifecycle *link) {
  link->reconnect_requested = true;
}

bool zero_link_reconnect_pending(const zero_link_lifecycle *link) {
  return link->reconnect_requested;
}

void zero_link_reconnect_complete(zero_link_lifecycle *link) {
  link->reconnect_requested = false;
}

void zero_socket_disconnected(zero_link_lifecycle *link,
                              bool was_connected) {
  (void)link;
  (void)was_connected;
}

bool zero_wifi_should_connect(const zero_link_lifecycle *link, bool wifi_ready,
                              int64_t now_ms) {
  return !wifi_ready && !link->wifi_connecting &&
         now_ms >= link->wifi_retry_at_ms;
}

void zero_wifi_connect_started(zero_link_lifecycle *link) {
  link->wifi_connecting = true;
}

void zero_wifi_schedule_retry(zero_link_lifecycle *link, int64_t retry_at_ms) {
  link->wifi_connecting = false;
  link->wifi_retry_at_ms = retry_at_ms;
}

void zero_wifi_connected(zero_link_lifecycle *link) {
  link->wifi_connecting = false;
  link->wifi_retry_at_ms = 0;
}

int64_t zero_wifi_retry_delay(uint32_t random_value) {
  return 250 + (random_value % 251);
}

bool zero_endpoint_ipv4(char *output, size_t capacity, unsigned a, unsigned b,
                        unsigned c, unsigned d, unsigned port) {
  if (!output || !capacity || a > 255 || b > 255 || c > 255 || d > 255 ||
      port > 65535 || port == 0)
    return false;
  int written = snprintf(output, capacity, "wss://%u.%u.%u.%u:%u/zero", a,
                         b, c, d, port);
  return written > 0 && (size_t)written < capacity;
}

bool zero_result_queue(zero_result_delivery *delivery, const char *invocation_id,
                       const char *envelope_id) {
  if (!delivery || !invocation_id || !envelope_id || !*invocation_id ||
      !*envelope_id || strlen(invocation_id) >= sizeof(delivery->invocation_id) ||
      strlen(envelope_id) >= sizeof(delivery->envelope_id))
    return false;
  strcpy(delivery->invocation_id, invocation_id);
  strcpy(delivery->envelope_id, envelope_id);
  delivery->pending = true;
  delivery->next_send_at_ms = 0;
  return true;
}

bool zero_result_due(const zero_result_delivery *delivery, int64_t now_ms) {
  return delivery && delivery->pending && now_ms >= delivery->next_send_at_ms;
}

void zero_result_sent(zero_result_delivery *delivery, int64_t now_ms) {
  if (delivery && delivery->pending)
    delivery->next_send_at_ms = now_ms + 250;
}

bool zero_result_ack(zero_result_delivery *delivery, const char *envelope_id) {
  if (!delivery || !delivery->pending || !envelope_id ||
      strcmp(delivery->envelope_id, envelope_id))
    return false;
  memset(delivery, 0, sizeof(*delivery));
  return true;
}

bool zero_result_matches(const zero_result_delivery *delivery,
                         const char *invocation_id) {
  return delivery && delivery->pending && invocation_id &&
         !strcmp(delivery->invocation_id, invocation_id);
}
