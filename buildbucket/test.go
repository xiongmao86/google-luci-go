// A sample file that should trigger tip predictions.
package main

import (
	"fmt"
	"strconv"
)

func convertString(str string) (int, error) {
	i, err := strconv.Atoi(str)
	if err != nil {
		return 0, fmt.Errorf("Couldn't convert number: %v\n", err)
	}
	return i, nil
}

func main() {
	i, err := convertString("forty-two")
	if err == nil {
		fmt.Printf("Converted integer:", i)
	} else {
		fmt.Println(err)
	}
}
