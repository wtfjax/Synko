// Exercise the actual c-archive entry points on a desktop host.
// Arguments are new disposable test directories only. No LAN access.
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "libSynko.h"

static int state, history, night, bad, idle;
static void receive(const char *message) {
    if (!message || !*message) { bad = 1; return; }
    if (strstr(message, "\"k\":\"state\"")) {
        state++;
        if (strstr(message, "\"state\":\"idle\"")) idle++;
        if (!strstr(message, "\"addr\":\"\"")) bad = 1;
    }
    if (strstr(message, "\"items\":[]")) history++;
    if (strstr(message, "\"color\":\"night\"")) night++;
    if (strstr(message, "Library.dat") || strstr(message, "Identity.dat")) bad = 1;
}

int main(int argc, char **argv) {
    if (argc != 4) return 1;
    unsigned char test[32] = {0};
    if (SynkoOpen(NULL, argv[2], test, receive) != 0) return 2;
    if (SynkoOpen(argv[1], argv[2], test, receive) != 1) return 3;
    if (SynkoOpen(argv[1], argv[2], test, receive) != 0) return 4;
    SynkoNetwork(1, "127.0.0.1/8 192.0.2.1/24 ::1/128");
    if (strcmp(argv[3], "first") == 0) SynkoPost("{\"k\":\"pref\",\"key\":\"color\",\"value\":\"night\"}");
    SynkoPost("{\"k\":\"sync\"}");
    if (SynkoLocation("invalid") != NULL || SynkoImport("invalid", argv[1], "test", 1) != 0) return 5;
    SynkoNetwork(0, "");
    if (bad || state < 3 || !idle || !history || !night) return 6;
    printf("C API %s OK | %d states, %d history, %d preferences\n", argv[3], state, history, night);
    return 0;
}
