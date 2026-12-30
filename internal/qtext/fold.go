package qtext

// signedLower lowers an ASCII letter and returns the byte as signed. Bytes
// with the high bit set compare as negative numbers.
func signedLower(c byte) int8 {
	if c >= 'A' && c <= 'Z' {
		return int8(c + ('a' - 'A'))
	}
	return int8(c)
}

// CompareFold compares two strings ignoring ASCII case and returns a
// negative, zero or positive number. Bytes above ASCII sort first.
func CompareFold(a, b string) int {
	var c1, c2 int8
	i := 0
	for {
		c1 = signedLower(At(a, i))
		c2 = signedLower(At(b, i))
		i++
		if !(c1 != 0 && c1 == c2) {
			break
		}
	}
	return int(c1) - int(c2)
}

// CompareFoldN is CompareFold over at most n bytes.
func CompareFoldN(a, b string, n uint) int {
	var c1, c2 int8 = 1, 1
	i := 0
	for n > 0 && c1 != 0 && c1 == c2 {
		n--
		c1 = signedLower(At(a, i))
		c2 = signedLower(At(b, i))
		i++
	}
	return int(c1) - int(c2)
}
