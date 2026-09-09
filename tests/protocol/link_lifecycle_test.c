#include "link_lifecycle.h"
#include <assert.h>
#include <string.h>

int main(void) {
  assert(ZERO_CONTROL_QUEUE_DEPTH >= 4);
  zero_link_lifecycle link = {0};
  assert(!zero_link_reconnect_pending(&link));
  zero_link_request_reconnect(&link);
  zero_link_request_reconnect(&link);
  assert(zero_link_reconnect_pending(&link));
  zero_link_reconnect_complete(&link);
  assert(!zero_link_reconnect_pending(&link));

  zero_socket_disconnected(&link, true);
  assert(!zero_link_reconnect_pending(&link));
  zero_socket_disconnected(&link, false);
  assert(!zero_link_reconnect_pending(&link));

  assert(zero_wifi_should_connect(&link, false, 0));
  zero_wifi_connect_started(&link);
  assert(!zero_wifi_should_connect(&link, false, 10000));
  zero_wifi_schedule_retry(&link, 12000);
  assert(!zero_wifi_should_connect(&link, false, 11999));
  assert(zero_wifi_should_connect(&link, false, 12000));
  zero_wifi_connect_started(&link);
  zero_wifi_connected(&link);
  assert(!zero_wifi_should_connect(&link, true, 20000));
  assert(zero_wifi_retry_delay(0) == 250);
  assert(zero_wifi_retry_delay(250) == 500);
  assert(zero_wifi_retry_delay(251) == 250);

  char endpoint[64];
  assert(zero_endpoint_ipv4(endpoint, sizeof(endpoint), 192, 168, 161, 93,
                            7443));
  assert(!strcmp(endpoint, "wss://192.168.161.93:7443/zero"));
  char too_small[8];
  assert(!zero_endpoint_ipv4(too_small, sizeof(too_small), 192, 168, 161,
                             93, 7443));

  zero_result_delivery result = {0};
  assert(zero_result_queue(&result, "invoke-1", "result-1"));
  assert(zero_result_matches(&result, "invoke-1"));
  assert(zero_result_due(&result, 100));
  zero_result_sent(&result, 100);
  assert(!zero_result_due(&result, 349));
  assert(zero_result_due(&result, 350));
  assert(!zero_result_ack(&result, "other"));
  assert(zero_result_ack(&result, "result-1"));
  assert(!result.pending);
  return 0;
}
