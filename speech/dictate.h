#pragma once
#include <stddef.h>
#include <stdint.h>
#include <stdbool.h>

#define SYNKO_RATE 16000
#define SYNKO_SECONDS 60
#define SYNKO_FRAMES (SYNKO_RATE * SYNKO_SECONDS)
#define SYNKO_TEXT 20001

enum { SYNKO_OK=0, SYNKO_SILENCE=1, SYNKO_ENGINE=2, SYNKO_CANCEL=3, SYNKO_LIMIT=4 };
// One invocation at a time per process. Mono 16-bit PCM never crosses the
// network boundary. Model comes from a private file OR the mapped APK asset.
int synko_dictate(const int16_t *pcm, size_t count, const char *path,
                  const void *mapped, size_t length, char *result,
                  bool (*cancelled)(void *), void *request);
int input_open(void);
void input_close(void);
void input_receive(const int16_t *data, size_t frames);
