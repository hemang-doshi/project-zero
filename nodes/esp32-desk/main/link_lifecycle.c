#include "link_lifecycle.h"

void zero_link_request_reconnect(zero_link_lifecycle *link) {
  link->reconnect_requested = true;
}

bool zero_link_reconnect_pending(const zero_link_lifecycle *link) {
  return link->reconnect_requested;
}

void zero_link_reconnect_complete(zero_link_lifecycle *link) {
  link->reconnect_requested = false;
}
