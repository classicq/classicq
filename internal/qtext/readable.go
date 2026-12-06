package qtext

// Readable maps every byte of the Quake character set to plain ASCII.
var Readable = [256]byte{
	'.', '_', '_', '_', '_', '.', '_', '_', '_', '_', 10, '_', 10, '>', '.', '.',
	'[', ']', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9', '.', '_', '_', '_',
}

func init() {
	for i := 32; i < 127; i++ {
		Readable[i] = byte(i)
		Readable[128+i] = byte(i)
	}
	Readable[127] = '_'
	Readable[128+127] = '_'
	for i := 0; i < 32; i++ {
		Readable[128+i] = Readable[i]
	}
	Readable[128] = '_'
	Readable[10+128] = '_'
	Readable[12+128] = '_'
}
