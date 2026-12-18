package rapidyenc

import (
	_ "github.com/srliao/rapidyenc/internal/kern/avx"
	_ "github.com/srliao/rapidyenc/internal/kern/avx2"
	_ "github.com/srliao/rapidyenc/internal/kern/clmul"
	_ "github.com/srliao/rapidyenc/internal/kern/ssse3"
	_ "github.com/srliao/rapidyenc/internal/kern/vbmi2"
	_ "github.com/srliao/rapidyenc/internal/kern/vpclmul"
)
