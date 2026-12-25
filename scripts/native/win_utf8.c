#define TT_WIN_UTF8_IMPL
#include "win_utf8.h"
#ifdef _WIN32

#include <errno.h>
#include <string.h>

/* espeak-ng's own path buffers hold 4096 bytes. */
#define MAX_WIDE 4400

static int widen(const char *s, wchar_t *w, int n) {
	if (MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, s, -1, w, n) == 0) {
		errno = ENOENT;
		return -1;
	}
	for (; *w; w++)
		if (*w == L'/')
			*w = L'\\';
	return 0;
}

FILE *tt_fopen_utf8(const char *path, const char *mode) {
	wchar_t wide[MAX_WIDE], wide_mode[16];
	if (widen(path, wide, MAX_WIDE) || widen(mode, wide_mode, 16))
		return NULL;
	return _wfopen(wide, wide_mode);
}

/* espeak-ng only looks at st_mode and st_size. */
int tt_stat_utf8(const char *path, struct stat *out) {
	wchar_t wide[MAX_WIDE];
	WIN32_FILE_ATTRIBUTE_DATA d;
	if (widen(path, wide, MAX_WIDE))
		return -1;
	if (!GetFileAttributesExW(wide, GetFileExInfoStandard, &d)) {
		errno = ENOENT;
		return -1;
	}
	memset(out, 0, sizeof *out);
	out->st_mode = (d.dwFileAttributes & FILE_ATTRIBUTE_DIRECTORY) ? S_IFDIR : S_IFREG;
	out->st_size = d.nFileSizeLow;
	return 0;
}

static BOOL narrow(const WIN32_FIND_DATAW *w, WIN32_FIND_DATAA *a) {
	memset(a, 0, sizeof *a);
	a->dwFileAttributes = w->dwFileAttributes;
	a->nFileSizeLow = w->nFileSizeLow;
	a->nFileSizeHigh = w->nFileSizeHigh;
	return WideCharToMultiByte(CP_UTF8, 0, w->cFileName, -1, a->cFileName, sizeof a->cFileName, NULL, NULL) != 0;
}

HANDLE tt_FindFirstFileUtf8(const char *path, WIN32_FIND_DATAA *out) {
	wchar_t wide[MAX_WIDE];
	WIN32_FIND_DATAW d;
	HANDLE h;
	if (widen(path, wide, MAX_WIDE))
		return INVALID_HANDLE_VALUE;
	h = FindFirstFileW(wide, &d);
	if (h != INVALID_HANDLE_VALUE && !narrow(&d, out))
		out->cFileName[0] = '.'; /* espeak-ng skips names that start with a dot */
	return h;
}

BOOL tt_FindNextFileUtf8(HANDLE h, WIN32_FIND_DATAA *out) {
	WIN32_FIND_DATAW d;
	while (FindNextFileW(h, &d))
		if (narrow(&d, out))
			return TRUE;
	return FALSE;
}

#endif
