#include "link_lifecycle.h"
#include <assert.h>

int main(void) {
  zero_link_lifecycle link = {0};
  assert(!zero_link_reconnect_pending(&link));
  zero_link_request_reconnect(&link);
  zero_link_request_reconnect(&link);
  assert(zero_link_reconnect_pending(&link));
  zero_link_reconnect_complete(&link);
  assert(!zero_link_reconnect_pending(&link));
  return 0;
}
