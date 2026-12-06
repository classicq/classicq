package engine

var Readablechars = [256]byte{
	'.', '_', '_', '_', '_', '.', '_', '_', '_', '_', 10, '_', 10, '>', '.', '.',
	'[', ']', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9', '.', '_', '_', '_',
}

func ReadableChars_Init() {
	for i := 32; i < 127; i++ {
		Readablechars[i] = byte(i)
		Readablechars[128+i] = byte(i)
	}
	Readablechars[127] = '_'
	Readablechars[128+127] = '_'
	for i := 0; i < 32; i++ {
		Readablechars[128+i] = Readablechars[i]
	}
	Readablechars[128] = '_'
	Readablechars[10+128] = '_'
	Readablechars[12+128] = '_'
}
