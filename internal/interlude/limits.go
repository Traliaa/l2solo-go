package interlude

import (
	"fmt"
	"os"
	"strconv"
)

func connectionLimit(key string) (int, error) {
	raw, set := os.LookupEnv(key)
	if !set {
		return 100, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 10000 {
		return 0, fmt.Errorf("%s must be an integer from 1 to 10000", key)
	}
	return n, nil
}
