#pragma once

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

#define ZERO_CONTROL_QUEUE_DEPTH 8

typedef struct {
  volatile bool reconnect_requested;
  volatile bool wifi_connecting;
  volatile int64_t wifi_retry_at_ms;
} zero_link_lifecycle;

typedef struct {
  bool pending;
  int64_t next_send_at_ms;
  char invocation_id[129];
  char envelope_id[129];
} zero_result_delivery;

void zero_link_request_reconnect(zero_link_lifecycle *link);
bool zero_link_reconnect_pending(const zero_link_lifecycle *link);
void zero_link_reconnect_complete(zero_link_lifecycle *link);
void zero_socket_disconnected(zero_link_lifecycle *link,
                              bool was_connected);
bool zero_wifi_should_connect(const zero_link_lifecycle *link, bool wifi_ready,
                              int64_t now_ms);
void zero_wifi_connect_started(zero_link_lifecycle *link);
void zero_wifi_schedule_retry(zero_link_lifecycle *link, int64_t retry_at_ms);
void zero_wifi_connected(zero_link_lifecycle *link);
int64_t zero_wifi_retry_delay(uint32_t random_value);
bool zero_endpoint_ipv4(char *output, size_t capacity, unsigned a, unsigned b,
                        unsigned c, unsigned d, unsigned port);
bool zero_result_queue(zero_result_delivery *delivery, const char *invocation_id,
                       const char *envelope_id);
bool zero_result_due(const zero_result_delivery *delivery, int64_t now_ms);
void zero_result_sent(zero_result_delivery *delivery, int64_t now_ms);
bool zero_result_ack(zero_result_delivery *delivery, const char *envelope_id);
bool zero_result_matches(const zero_result_delivery *delivery,
                         const char *invocation_id);
