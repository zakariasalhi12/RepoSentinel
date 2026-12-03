package data

func MergeMaps(a, b map[string]bool) map[string]bool {
	result := make(map[string]bool)

	for key, value := range a {
		result[key] = value
	}

	for key, value := range b {
		result[key] = value
	}

	return result
}
