package qtext

// char is signed on x86, so bytes with the high bit set
// compare as negative numbers.
func signedLower(c byte) int8 {
	if c >= 'A' && c <= 'Z' {
		return int8(c + ('a' - 'A'))
	}
	return int8(c)
}

// CompareFold compares two strings ignoring ASCII case and returns a
// negative, zero or positive number. Bytes above ASCII sort first.
func CompareFold(s1, s2 string) int {
	var c1, c2 int8
	i := 0
	for {
		c1 = signedLower(At(s1, i))
		c2 = signedLower(At(s2, i))
		i++
		if !(c1 != 0 && c1 == c2) {
			break
		}
	}
	return int(c1) - int(c2)
}

// CompareFoldN is CompareFold over at most n bytes.
func CompareFoldN(s1, s2 string, n uint) int {
	var c1, c2 int8 = 1, 1
	i := 0
	for n > 0 && c1 != 0 && c1 == c2 {
		n--
		c1 = signedLower(At(s1, i))
		c2 = signedLower(At(s2, i))
		i++
	}
	return int(c1) - int(c2)
}
