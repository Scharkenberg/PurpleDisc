/* The Go runtime of a C archive starts from a constructor that reads argc and argv. glibc passes
 * them, musl does not (golang.org/issue/13492), so patch.sh moves that constructor into the
 * section go_init and this one calls it with a block laid out as the kernel's: argv, the
 * environment, then an empty auxiliary vector, for which Go reads /proc/self/auxv instead. */
#include <stdlib.h>

extern char **environ;

typedef void (*go_init_fn)(int, char **);
#define HIDDEN __attribute__((visibility("hidden")))
extern HIDDEN go_init_fn __start_go_init[], __stop_go_init[];

__attribute__((constructor)) static void start_go(void) {
  size_t envs = 0;
  while (environ && environ[envs]) envs++;
  /* Never freed: the runtime reads it from its own thread. */
  char **block = calloc(envs + 5, sizeof *block);
  if (!block) abort();
  block[0] = "purpledisc";
  for (size_t i = 0; i < envs; i++) block[2 + i] = environ[i];
  for (go_init_fn *init = __start_go_init; init < __stop_go_init; init++) (*init)(1, block);
}
