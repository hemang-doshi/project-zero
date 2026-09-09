#pragma once

#include <stdbool.h>

typedef struct {
  volatile bool reconnect_requested;
} zero_link_lifecycle;

void zero_link_request_reconnect(zero_link_lifecycle *link);
bool zero_link_reconnect_pending(const zero_link_lifecycle *link);
void zero_link_reconnect_complete(zero_link_lifecycle *link);
