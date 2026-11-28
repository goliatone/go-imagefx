#ifndef GLYPH_SUPPORT_H
#define GLYPH_SUPPORT_H
#include <stddef.h>
void qsort(void*,size_t,size_t,int(*)(const void*,const void*));
long strtol(const char*,char**,int);
char *getenv(const char*);
void *malloc(size_t);
void *calloc(size_t,size_t);
void *realloc(void*,size_t);
void free(void*);
int snprintf(char*,size_t,const char*,...);
#endif
