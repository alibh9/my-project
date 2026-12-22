/* A stand-in RP1210 driver for testing without hardware: one engine
 * controller (address 0) that is switched on but not running. Build:
 *   i686-w64-mingw32-gcc -shared -static -Wl,--kill-at -o TESTRP32.dll fake_rp1210.c
 */
#include <windows.h>
#include <string.h>

#define API __declspec(dllexport) short WINAPI
#define QUEUE 64

static struct { short n; unsigned char b[64]; } q[QUEUE];
static int head, tail, filters, claimed, cleared;
static DWORD last;

static void put(unsigned long pgn, const void *data, int len) {
    unsigned char *b = q[tail % QUEUE].b;
    memset(b, 0, 4);
    b[4] = pgn; b[5] = pgn >> 8; b[6] = pgn >> 16; b[7] = 6; b[8] = 0; b[9] = 255;
    memcpy(b + 10, data, len);
    q[tail++ % QUEUE].n = (short)(10 + len);
}

API RP1210_ClientConnect(HWND w, short dev, char *proto, long tx, long rx, short pack) {
    (void)w; (void)tx; (void)rx; (void)pack;
    if (dev != 1) return 134;
    /* like an RP1210A driver: no Baud=Auto, and no J1708 on this one */
    return strcmp(proto, "J1939") == 0 ? 0 : 136;
}
API RP1210_ClientDisconnect(short id) { (void)id; filters = claimed = 0; return 0; }
API RP1210_SendCommand(short cmd, short id, char *data, short n) {
    (void)id;
    if (cmd == 3) { filters = 1; return 0; }
    if (cmd == 19 && n == 10 && (unsigned char)data[0] == 0xF9) { claimed = 1; return 0; }
    return 144;
}
API RP1210_SendMessage(short id, char *m, short n, short notify, short block) {
    unsigned char *d = (unsigned char *)m;
    unsigned long want;
    (void)id; (void)notify; (void)block;
    if (!claimed || n < 9 || d[0] != 0x00 || d[1] != 0xEA) return 142;
    want = d[6] | d[7] << 8 | (unsigned long)d[8] << 16;
    if (want == 65227) put(want, "\x00\xff\x64\x00\x01\x02\xff\xff", 8);
    if (want == 65259) put(want, "TESTMAKE*TESTMODEL*SN123**", 26);
    if (want == 65235 && d[5] == 0) {
        unsigned char ack[8] = {0, 255, 255, 255, 0xF9, 0xD3, 0xFE, 0};
        cleared = 1; put(59392, ack, 8);
    }
    if (want == 65228 && d[5] == 0) {
        unsigned char nack[8] = {1, 255, 255, 255, 0xF9, 0xCC, 0xFE, 0};
        put(59392, nack, 8);
    }
    return 0;
}
API RP1210_ReadMessage(short id, char *buf, short size, short block) {
    short n;
    (void)id; (void)block;
    if (filters && GetTickCount() - last > 200) {
        last = GetTickCount();
        put(61444, "\xff\xff\x7d\x00\x00\xff\xff\xff", 8);
        put(65262, "\x80\xff\xff\xff\xff\xff\xff\xff", 8);
        put(65226, cleared ? "\x00\xff\x00\x00\x00\x00\xff\xff" : "\x04\xff\x6e\x00\x03\x05\xff\xff", 8);
    }
    if (head == tail) return 0;
    n = q[head % QUEUE].n;
    if (n > size) return -139;
    memcpy(buf, q[head++ % QUEUE].b, n);
    return n;
}
API RP1210_GetErrorMsg(short code, char *text) { (void)code; strcpy(text, "TEST DRIVER ERROR"); return 0; }
