#!/bin/sh
# The sandbox of the C demo: a throwaway git repo with a small C program,
# the "ao" theme and a clean config. Run: . docs/demo/setup-c.sh
export XDG_CONFIG_HOME=$(mktemp -d)
mkdir -p "$XDG_CONFIG_HOME/kobza"
cat > "$XDG_CONFIG_HOME/kobza/config.toml" <<'TOML'
theme = "ao"

[editor]
line-number = "absolute"
TOML

cd "$(mktemp -d)" || return
git init -q
git config user.email demo@example.com
git config user.name demo
cat > main.c <<'C'
#include <stdio.h>
#include <stdlib.h>

// A growable array of ints.
typedef struct {
	int *data;
	size_t len;
	size_t cap;
} Vec;

// vec_init makes an empty vector.
static void vec_init(Vec *v) {
	v->data = NULL;
	v->len = 0;
	v->cap = 0;
}

// vec_push appends x, growing the storage when it is full.
static int vec_push(Vec *v, int x) {
	if (v->len == v->cap) {
		size_t cap = v->cap ? v->cap * 2 : 4;
		int *data = realloc(v->data, cap * sizeof(int));
		if (data == NULL) {
			return -1;
		}
		v->data = data;
		v->cap = cap;
	}
	v->data[v->len++] = x;
	return 0;
}

// vec_sum adds up every element.
static long vec_sum(const Vec *v) {
	long sum = 0;
	for (size_t i = 0; i < v->len; i++) {
		sum += v->data[i];
	}
	return sum;
}

// vec_free gives the storage back.
static void vec_free(Vec *v) {
	free(v->data);
	vec_init(v);
}

int main(void) {
	Vec v;
	vec_init(&v);
	for (int i = 1; i <= 10; i++) {
		vec_push(&v, i * i);
	}
	printf("%zu squares, sum %ld\n", v.len, vec_sum(&v));
	vec_free(&v);
	return 0;
}
C
mkdir -p tests include
printf '#include "../include/vec.h"\n\nint main(void) { return 0; }\n' > tests/vec_test.c
printf '#ifndef VEC_H\n#define VEC_H\n\n#include <stddef.h>\n\n#endif\n' > include/vec.h
printf 'CC = cc\nCFLAGS = -Wall -Wextra -O2\n\nmain: main.c\n\t$(CC) $(CFLAGS) -o main main.c\n' > Makefile
printf '# demo\n' > README.md
git add -A && git commit -qm init
# uncommitted changes, so the gutter has bars to show
sed -i 's/cap \* 2 : 4/cap * 2 : 8/' main.c
sed -i '/v->cap = cap;/a\	// the storage moved, so the old pointer is gone' main.c
