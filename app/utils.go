package main

func longestCommonPrefix(strs []string) string {
	if len(strs) == 0 {
		return ""
	}

	if len(strs) == 1 {
		return strs[0]
	}

	// Find the minimum length among all strings
	minLen := len(strs[0])
	for _, str := range strs[1:] {
		if len(str) < minLen {
			minLen = len(str)
		}
	}

	// Compare characters at each position across all strings
	for i := 0; i < minLen; i++ {
		char := strs[0][i]
		for _, str := range strs[1:] {
			if str[i] != char {
				return strs[0][:i]
			}
		}
	}

	return strs[0][:minLen]
}
