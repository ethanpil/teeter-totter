/* Included before every espeak-ng source file (see native.sh).
 *
 * On Windows espeak-ng opens its data through narrow functions whose code page
 * depends on the C runtime, the locale and the Windows version, so a folder such
 * as C:\Users\José fails. These wrappers take UTF-8 everywhere and call the wide
 * functions instead. On other systems this file does nothing. */
#ifndef TT_WIN_UTF8_H
#define TT_WIN_UTF8_H
#ifdef _WIN32

#ifndef WIN32_LEAN_AND_MEAN
#define WIN32_LEAN_AND_MEAN
#endif
#include <winsock2.h>
#include <windows.h>
#include <stdio.h>
#include <sys/types.h>
#include <sys/stat.h>
/* With _FILE_OFFSET_BITS=64 mingw defines stat as _stat64. */
#undef stat

FILE *tt_fopen_utf8(const char *path, const char *mode);
int tt_stat_utf8(const char *path, struct stat *out);
HANDLE tt_FindFirstFileUtf8(const char *path, WIN32_FIND_DATAA *out);
BOOL tt_FindNextFileUtf8(HANDLE h, WIN32_FIND_DATAA *out);

#ifndef TT_WIN_UTF8_IMPL
#undef FindFirstFileA
#undef FindNextFileA
#define fopen(p, m) tt_fopen_utf8((p), (m))
#define stat(p, b) tt_stat_utf8((p), (b))
#define FindFirstFileA(p, d) tt_FindFirstFileUtf8((p), (d))
#define FindNextFileA(h, d) tt_FindNextFileUtf8((h), (d))
#endif

#endif /* _WIN32 */
#endif
