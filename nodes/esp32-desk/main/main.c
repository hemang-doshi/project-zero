#include "zero_release.h"
#include "bootloader_random.h"
#include "desk_protocol.h"
#include "device_identity.h"
#include "display.h"
#include "link_lifecycle.h"
#include "driver/gpio.h"
#include "driver/uart.h"
#include "esp_event.h"
#include "esp_netif.h"
#include "esp_random.h"
#include "esp_system.h"
#include "esp_task_wdt.h"
#include "esp_timer.h"
#include "esp_websocket_client.h"
#include "esp_wifi.h"
#include "freertos/FreeRTOS.h"
#include "freertos/queue.h"
#include "freertos/task.h"
#include "lwip/ip4_addr.h"
#include "mdns.h"
#include "nvs_flash.h"
#include <inttypes.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/time.h>
#include <time.h>

static nvs_handle_t nvs;
static char key[512], csr[1024], fingerprint[65], cert[2048], ca[2048],
    endpoint[192];
static char rx[8193], serial_line[8193];
static size_t rx_used, serial_used;
static bool serial_overflow;
static QueueHandle_t messages, audio_messages;
static esp_websocket_client_handle_t ws;
static volatile bool connected, wifi_ready;
static volatile bool socket_teardown;
static bool welcomed;
static int64_t panel_test_until, debug_at;
static unsigned queue_overflows;
static zero_link_lifecycle link_lifecycle;
static zero_result_delivery result_delivery;
static char result_body[384];
static uint64_t audio_sequence;
static unsigned audio_received, audio_accepted;
static int64_t audio_age;
static char session_id[129];
static zero_view view;
static uint32_t sequence;
static char boot_nonce[33];
static int64_t last_heartbeat, last_screen, view_elapsed, view_at;
static const char *str(const cJSON *v, const char *k) {
  cJSON *p = cJSON_GetObjectItemCaseSensitive(v, k);
  return cJSON_IsString(p) ? p->valuestring : "";
}
static void put(const char *k, const char *v) {
  ESP_ERROR_CHECK(nvs_set_str(nvs, k, v));
}
static bool safe_id(const char *s) {
  if (!*s || strlen(s) > 128)
    return false;
  for (; *s; s++)
    if (!((*s >= 'a' && *s <= 'z') || (*s >= 'A' && *s <= 'Z') ||
          (*s >= '0' && *s <= '9') || *s == '-' || *s == '_' || *s == ':' ||
          *s == '.'))
      return false;
  return true;
}
static bool send_message_id(const char *type, const char *body,
                            const char *message_id) {
  if (!connected)
    return false;
  char out[2048], stamp[32];
  time_t now = time(NULL);
  struct tm tm;
  gmtime_r(&now, &tm);
  strftime(stamp, sizeof(stamp), "%Y-%m-%dT%H:%M:%SZ", &tm);
  int n = snprintf(
      out, sizeof(out),
      "{\"zero\":\"0.1\",\"type\":\"%s\",\"id\":\"%s\","
      "\"time\":\"%s\",\"source\":\"node:desk-display-01\",\"target\":"
      "\"runtime\",\"classification\":\"PRIVATE\",\"body\":%s}",
      type, message_id, stamp, body);
  if (n <= 0 || n >= (int)sizeof(out) ||
      esp_websocket_client_send_text(ws, out, n, pdMS_TO_TICKS(2500)) != n) {
    printf("ZERO SEND FAILED type=%s\n", type);
    return false;
  }
  return true;
}

static bool send_message(const char *type, const char *body) {
  char message_id[80];
  snprintf(message_id, sizeof(message_id), "button:%s:%" PRIu32, boot_nonce,
           ++sequence);
  return send_message_id(type, body, message_id);
}
static void websocket_event(void *arg, esp_event_base_t base, int32_t id,
                            void *data) {
  (void)arg;
  (void)base;
  esp_websocket_event_data_t *e = data;
  if (id == WEBSOCKET_EVENT_CONNECTED) {
    puts("ZERO SOCKET CONNECTED");
    connected = true;
    rx_used = 0;
  } else if (id == WEBSOCKET_EVENT_DISCONNECTED) {
    printf("ZERO SOCKET DISCONNECTED type=%d tls=%ld stack=%d errno=%d http=%d heap=%lu\n",
           e->error_handle.error_type,
           (long)e->error_handle.esp_tls_last_esp_err,
           e->error_handle.esp_tls_stack_err,
           e->error_handle.esp_transport_sock_errno,
           e->error_handle.esp_ws_handshake_status_code,
           (unsigned long)esp_get_free_heap_size());
    bool was_connected = connected;
    connected = false;
    rx_used = 0;
    if (!socket_teardown) {
      zero_socket_disconnected(&link_lifecycle, was_connected);
    }
  } else if (id == WEBSOCKET_EVENT_DATA) {
    if (e->op_code != 1 && e->op_code != 0)
      return;
    if (e->payload_len > 8192 || e->data_len < 0 ||
        rx_used + (size_t)e->data_len > 8192) {
      printf("ZERO FRAME BOUNDS len=%d used=%u chunk=%d\n",e->payload_len,(unsigned)rx_used,e->data_len);
      zero_link_request_reconnect(&link_lifecycle);
      rx_used = 0;
      return;
    }
    if (e->payload_offset == 0 && e->op_code == 1)
      rx_used = 0;
    memcpy(rx + rx_used, e->data_ptr, e->data_len);
    rx_used += e->data_len;
    if (e->payload_offset + e->data_len == e->payload_len && e->fin) {
      rx[rx_used] = 0;
      if(rx_used<1024 && strstr(rx,"\"type\":\"display.telemetry\"")) {
        char latest[1024]={0};memcpy(latest,rx,rx_used+1);xQueueOverwrite(audio_messages,latest);
      } else {
        char *queued = malloc(rx_used + 1);
        if (!queued) {
          queue_overflows++;
          puts("ZERO COMMAND ALLOCATION FAILED");
          zero_link_request_reconnect(&link_lifecycle);
        } else {
          memcpy(queued, rx, rx_used + 1);
          if (xQueueSend(messages, &queued, 0) != pdTRUE) {
            free(queued);
            queue_overflows++;
            puts("ZERO COMMAND QUEUE OVERFLOW");
            zero_link_request_reconnect(&link_lifecycle);
          }
        }
      }
      rx_used = 0;
    }
  }
}
static void wifi_event(void *arg, esp_event_base_t base, int32_t id,
                       void *data) {
  (void)arg;
  if (base == IP_EVENT && id == IP_EVENT_STA_GOT_IP) {
    wifi_ready = true;
    zero_wifi_connected(&link_lifecycle);
  } else if (base == WIFI_EVENT && id == WIFI_EVENT_STA_DISCONNECTED) {
    printf("ZERO WIFI LOST reason=%u\n",((wifi_event_sta_disconnected_t*)data)->reason);
    wifi_ready = false;
    zero_link_request_reconnect(&link_lifecycle);
    zero_wifi_schedule_retry(&link_lifecycle,
                             esp_timer_get_time() / 1000 +
                                 zero_wifi_retry_delay(esp_random()));
  }
}
static void handle(const char *message) {
  cJSON *root = zero_json(message);
  if (!root)
    return;
  if (strcmp(str(root, "zero"), "0.1") ||
      strcmp(str(root, "source"), "runtime"))
    return;
  struct tm runtime_time = {0};
  const char *stamp = str(root, "time");
  const char *fraction = strptime(stamp, "%Y-%m-%dT%H:%M:%S", &runtime_time);
  if (fraction && !strcmp(str(root,"type"),"session.welcome")) {
    struct timeval tv = {.tv_sec = mktime(&runtime_time)};
    if (*fraction=='.') { int scale=100000; for(fraction++; *fraction>='0'&&*fraction<='9'&&scale;fraction++,scale/=10)tv.tv_usec+=(*fraction-'0')*scale; }
    if (tv.tv_sec > 1700000000)
      settimeofday(&tv, NULL);
  }
  const char *type = str(root, "type");
  cJSON *body = cJSON_GetObjectItemCaseSensitive(root, "body");
  if (!strcmp(type, "session.welcome")) {
    const char *s = str(body, "session_id");
    if (!safe_id(s))
      return;
    strcpy(session_id, s);
    welcomed = true;
    audio_sequence=0;
    send_message("node.register", "{\"render_schema\":\"0.2\",\"artwork\":\"rgb565-32\",\"audio\":\"levels-v2\",\"firmware\":"
                                  "\"" ZERO_VERSION "\",\"build\":\"" ZERO_BUILD "\",\"capabilities\":["
                                  "\"display.render\",\"display.clear\"]}");
    printf("ZERO ONLINE uptime_ms=%" PRId64 " heap=%lu\n",
           esp_timer_get_time() / 1000,
           (unsigned long)esp_get_free_heap_size());
  } else if (!strcmp(type, "ack") &&
             zero_result_ack(&result_delivery, str(body, "id"))) {
    puts("ZERO RESULT ACKNOWLEDGED");
  } else if (!strcmp(type,"display.telemetry") && welcomed) {
    audio_received++;
    zero_levels levels;
    if(!zero_audio_object(body,&levels)||strcmp(levels.session_id,session_id))return;
    char receipt[256];snprintf(receipt,sizeof(receipt),"{\"session_id\":\"%s\",\"sequence\":%llu}",session_id,(unsigned long long)levels.sequence);
    send_message("display.telemetry.ack",receipt);
    if(!fraction)return;
    struct timeval current;gettimeofday(&current,NULL);
    int64_t sent=(int64_t)mktime(&runtime_time)*1000;
    if(*fraction=='.'){int scale=100;for(fraction++;*fraction>='0'&&*fraction<='9'&&scale;fraction++,scale/=10)sent+=(*fraction-'0')*scale;}
    int64_t age=(int64_t)current.tv_sec*1000+current.tv_usec/1000-sent;
    audio_age=age;
    if(age< -1000||age>500)return;
    if(levels.sequence>audio_sequence){
      audio_accepted++;
      audio_sequence=levels.sequence;
      display_levels(levels.level,levels.bass,esp_timer_get_time()/1000);
    }
  } else if (!strcmp(type, "capability.invoke") && welcomed) {
    const char *id = str(body, "id"), *cap = str(body, "capability");
    if (!safe_id(id))
      return;
    if (zero_result_matches(&result_delivery, id)) {
      result_delivery.next_send_at_ms = 0;
      return;
    }
    char invocation[129];
    strcpy(invocation, id);
    bool ok = false;
    if (!strcmp(cap, "display.clear")) {
      memset(&view, 0, sizeof(view));
      view.idle = true;
      ok = true;
    } else if (!strcmp(cap, "display.render")) {
      zero_view next;
      if (zero_view_object(cJSON_GetObjectItemCaseSensitive(body, "input"),
                           &next)) {
        view = next;
        ok = true;
      }
    }
    if (ok) {
      view_elapsed = view.elapsed_ms;
      int64_t now_ms = (int64_t)time(NULL) * 1000;
      if (view.running && view.since_ms > 0 && now_ms > view.since_ms)
        view_elapsed += now_ms - view.since_ms;
      view_at = esp_timer_get_time() / 1000;
      if(esp_timer_get_time()/1000>=panel_test_until)display_status(&view, true, view_elapsed);
    }
    int64_t render_completed_ms = (int64_t)time(NULL) * 1000;
    int64_t render_duration_ms = 0;
    if (ok) {
      int64_t started = view_at;
      int64_t completed = esp_timer_get_time() / 1000;
      struct timeval rendered_at;
      gettimeofday(&rendered_at, NULL);
      render_completed_ms = (int64_t)rendered_at.tv_sec * 1000 + rendered_at.tv_usec / 1000;
      render_duration_ms = completed - started;
    }
    snprintf(result_body, sizeof(result_body),
             "{\"id\":\"%s\",\"status\":\"%s\",\"output\":{\"revision\":%lld,\"render_completed_ms\":%lld,\"render_duration_ms\":%lld}}",
             invocation, ok ? "SUCCEEDED" : "REJECTED",
             (long long)view.revision, (long long)render_completed_ms,
             (long long)render_duration_ms);
    char result_id[80];
    snprintf(result_id, sizeof(result_id), "button:%s:%" PRIu32, boot_nonce,
             ++sequence);
    zero_result_queue(&result_delivery, invocation, result_id);
  }
}
static void serial_command(const char *line) {
  if(!strcmp(line,"PANELGRAY")){panel_test_until=esp_timer_get_time()/1000+30000;display_gray_test();puts("ZERO PANEL GRAY 30 SECONDS");return;}
  if(!strcmp(line,"PANELTEST")){panel_test_until=esp_timer_get_time()/1000+15000;display_test();puts("ZERO PANEL WHITE 15 SECONDS");return;}
  if (!strcmp(line, "CSR")) {
    printf("ZERO FINGERPRINT %s\nZERO CSR BEGIN\n%sZERO CSR END\n", fingerprint,
           csr);
    return;
  }
  cJSON *root = zero_json(line);
  if (!root || strcmp(str(root, "op"), "provision"))
    return;
  const char *ssid = str(root, "ssid"), *password = str(root, "password"),
             *url = str(root, "endpoint"), *c = str(root, "certificate"),
             *a = str(root, "ca");
  cJSON *ts = cJSON_GetObjectItemCaseSensitive(root, "time");
  if (strlen(ssid) > 32 || strlen(password) > 64 ||
      strlen(url) >= sizeof(endpoint) || strncmp(url, "wss://", 6) ||
      strlen(c) >= sizeof(cert) || strlen(a) >= sizeof(ca) ||
      !strstr(c, "BEGIN CERTIFICATE") || !strstr(a, "BEGIN CERTIFICATE") ||
      !cJSON_IsNumber(ts) || ts->valuedouble < 1700000000) {
    puts("ZERO PROVISION REJECTED");
    return;
  }
  put("ssid", ssid);
  put("password", password);
  put("endpoint", url);
  put("certificate", c);
  put("ca", a);
  ESP_ERROR_CHECK(nvs_set_i64(nvs, "epoch", (int64_t)ts->valuedouble));
  ESP_ERROR_CHECK(nvs_commit(nvs));
  puts("ZERO PROVISIONED");
  fflush(stdout);
  vTaskDelay(pdMS_TO_TICKS(100));
  esp_restart();
}
void app_main(void) {
  setenv("TZ", "UTC0", 1);
  tzset();
  ESP_ERROR_CHECK(nvs_flash_init());
  ESP_ERROR_CHECK(nvs_open("zero", NVS_READWRITE, &nvs));
  display_init();
  bootloader_random_enable();
  device_identity(nvs, key, sizeof(key), csr, sizeof(csr), fingerprint);
  unsigned char nonce[16];
  esp_fill_random(nonce, sizeof(nonce));
  for (int i = 0; i < 16; i++)
    snprintf(boot_nonce + 2 * i, 3, "%02x", nonce[i]);
  bootloader_random_disable();
  display_pairing(fingerprint);
  printf("ZERO READY reset=%d fingerprint=%s\n", esp_reset_reason(),
         fingerprint);
  messages = xQueueCreate(ZERO_CONTROL_QUEUE_DEPTH, sizeof(char *));
  audio_messages=xQueueCreate(1,1024);
  configASSERT(audio_messages);
  configASSERT(messages);
  gpio_config_t button = {.pin_bit_mask = 1ULL << 0,
                          .mode = GPIO_MODE_INPUT,
                          .pull_up_en = GPIO_PULLUP_ENABLE};
  ESP_ERROR_CHECK(gpio_config(&button));
  ESP_ERROR_CHECK(uart_driver_install(UART_NUM_0, 4096, 0, 0, NULL, 0));
  uart_set_baudrate(UART_NUM_0, 115200);
  ESP_ERROR_CHECK(esp_netif_init());
  ESP_ERROR_CHECK(esp_event_loop_create_default());
  esp_netif_create_default_wifi_sta();
  wifi_init_config_t wi = WIFI_INIT_CONFIG_DEFAULT();
  ESP_ERROR_CHECK(esp_wifi_init(&wi));
  ESP_ERROR_CHECK(esp_event_handler_register(WIFI_EVENT, ESP_EVENT_ANY_ID,
                                             wifi_event, NULL));
  ESP_ERROR_CHECK(esp_event_handler_register(IP_EVENT, IP_EVENT_STA_GOT_IP,
                                             wifi_event, NULL));
  wifi_config_t conf = {0};
  size_t n = sizeof(conf.sta.ssid);
  esp_err_t provisioned = nvs_get_str(nvs, "ssid", (char *)conf.sta.ssid, &n);
  n = sizeof(conf.sta.password);
  nvs_get_str(nvs, "password", (char *)conf.sta.password, &n);
  n = sizeof(cert);
  nvs_get_str(nvs, "certificate", cert, &n);
  n = sizeof(ca);
  nvs_get_str(nvs, "ca", ca, &n);
  n = sizeof(endpoint);
  nvs_get_str(nvs, "endpoint", endpoint, &n);
  int64_t epoch = 0;
  nvs_get_i64(nvs, "epoch", &epoch);
  struct timeval tv = {.tv_sec = epoch};
  settimeofday(&tv, NULL);
  if (provisioned == ESP_OK && cert[0] && ca[0]) {
    ESP_ERROR_CHECK(esp_wifi_set_mode(WIFI_MODE_STA));
    ESP_ERROR_CHECK(esp_wifi_set_config(WIFI_IF_STA, &conf));
    ESP_ERROR_CHECK(esp_wifi_start());
    ESP_ERROR_CHECK(esp_wifi_set_ps(WIFI_PS_NONE));
    ESP_ERROR_CHECK(mdns_init());
  }
  ESP_ERROR_CHECK(esp_task_wdt_add(NULL));
  zero_button button_state = {0};
  bool was_connected = false;
  while (1) {
    int64_t now = esp_timer_get_time() / 1000;
    unsigned char ch;
    while (uart_read_bytes(UART_NUM_0, &ch, 1, 0) == 1) {
      if (ch == '\n') {
        if (!serial_overflow) {
          serial_line[serial_used] = 0;
          serial_command(serial_line);
        }
        serial_used = 0;
        serial_overflow = false;
      } else if (ch != '\r') {
        if (serial_used < 8192)
          serial_line[serial_used++] = ch;
        else
          serial_overflow = true;
      }
    }
    if (provisioned == ESP_OK &&
        zero_wifi_should_connect(&link_lifecycle, wifi_ready, now)) {
      esp_err_t connect_result = esp_wifi_connect();
      if (connect_result == ESP_OK)
        zero_wifi_connect_started(&link_lifecycle);
      else
        zero_wifi_schedule_retry(&link_lifecycle,
                                 now + zero_wifi_retry_delay(esp_random()));
    }
    if (zero_link_reconnect_pending(&link_lifecycle)) {
      welcomed = false;
      connected = false;
      was_connected = false;
      rx_used = 0;
      audio_sequence = 0;
      if (ws) {
        socket_teardown = true;
        esp_websocket_client_stop(ws);
        esp_websocket_client_destroy(ws);
        ws = NULL;
        socket_teardown = false;
      }
      if (messages) {
        char *queued = NULL;
        while (xQueueReceive(messages, &queued, 0) == pdTRUE)
          free(queued);
      }
      if (audio_messages)
        xQueueReset(audio_messages);
      zero_link_reconnect_complete(&link_lifecycle);
      puts("ZERO SOCKET RESET REQUEST COMPLETED");
    }
    if (wifi_ready && !ws) {
      mdns_result_t *found = NULL;
      if (mdns_query_ptr("_zero", "_tcp", 1500, 4, &found) == ESP_OK) {
        bool runtime_discovered = false;
        for (mdns_result_t *p = found; p; p = p->next) {
          for (mdns_ip_addr_t *address = p->addr; address;
               address = address->next) {
            if (address->addr.type == ESP_IPADDR_TYPE_V4 && p->port &&
                zero_endpoint_ipv4(
                    endpoint, sizeof(endpoint),
                    IP2STR(&address->addr.u_addr.ip4), p->port)) {
              printf("ZERO RUNTIME DISCOVERED %s\n", endpoint);
              runtime_discovered = true;
              break;
            }
          }
          if (runtime_discovered)
            break;
        }
        mdns_query_results_free(found);
      }
      esp_websocket_client_config_t cfg = {.uri = endpoint,
                                           .cert_pem = ca,
                                           .client_cert = cert,
                                           .client_key = key,
                                           .cert_common_name = "zero.local",
                                           .disable_auto_reconnect = false,
                                           .reconnect_timeout_ms = 1000,
                                           .network_timeout_ms = 10000,
                                           .keep_alive_enable = true,
                                           .keep_alive_idle = 5,
                                           .keep_alive_interval = 5,
                                           .keep_alive_count = 3,
                                           .buffer_size = 2048,
                                           .task_stack = 8192};
      ws = esp_websocket_client_init(&cfg);
      configASSERT(ws);
      esp_websocket_register_events(ws, WEBSOCKET_EVENT_ANY, websocket_event,
                                    NULL);
      ESP_ERROR_CHECK(esp_websocket_client_start(ws));
    }
    if (connected && !was_connected) {
      welcomed = false;
      send_message("session.hello",
                   "{\"versions\":[\"0.1\"],\"max_frame\":8192}");
    }
    if (!connected)
      welcomed = false;
    was_connected = connected;
    char *message = NULL;
    while (xQueueReceive(messages, &message, 0) == pdTRUE) {
      handle(message);
      free(message);
      message = NULL;
    }
    if (zero_result_due(&result_delivery, now) &&
        send_message_id("capability.result", result_body,
                        result_delivery.envelope_id))
      zero_result_sent(&result_delivery, now);
    char audio_message[1024];
    if(xQueueReceive(audio_messages,audio_message,0)==pdTRUE)handle(audio_message);
    if (zero_button_update(&button_state, gpio_get_level(0) == 0, now) &&
        welcomed) {
      char body[256];
      snprintf(body, sizeof(body),
               "{\"type\":\"input.button\",\"session_id\":\"%s\"}", session_id);
      send_message("event.publish", body);
      puts("ZERO BUTTON");
    }
    if (welcomed && now - last_heartbeat >= 30000) {
      char body[128];
      snprintf(body, sizeof(body),
               "{\"heap\":%lu,\"minimum_heap\":%lu,\"reset_reason\":%d}",
               (unsigned long)esp_get_free_heap_size(),
               (unsigned long)esp_get_minimum_free_heap_size(),
               esp_reset_reason());
      send_message("node.heartbeat", body);
      printf("ZERO HEALTH %s audio_rx=%u audio_ok=%u audio_age=%lld media=%s\n", body,audio_received,audio_accepted,(long long)audio_age,view.media);
      last_heartbeat = now;
    }
    if (cert[0] && now>=panel_test_until && now - last_screen >= 1000) {
      display_status(&view, welcomed,
                     view_elapsed + (view.running ? now - view_at : 0));
      last_screen = now;
    }
    if(cert[0] && now>=panel_test_until)display_animate(now,welcomed);
    if(now-debug_at>=10000){printf("ZERO LINK wifi=%d socket=%d welcomed=%d queue_overflows=%u audio_rx=%u audio_ok=%u\n",wifi_ready,connected,welcomed,queue_overflows,audio_received,audio_accepted);debug_at=now;}
    esp_task_wdt_reset();
    vTaskDelay(pdMS_TO_TICKS(10));
  }
}
