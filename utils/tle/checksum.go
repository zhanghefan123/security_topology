package tle

import "unicode"

// TleCheckSum 进行校验和的计算
func TleCheckSum(tle string) int {
	sumNum := 0
	for _, c := range tle {
		// 检查字符是否是数字
		if unicode.IsDigit(c) {
			sumNum += int(c - '0') // 将字符转换为数字
		} else if c == '-' {
			// 负号计算
			sumNum += 1
		}
	}
	// 返回校验和的最后一位
	return sumNum % 10
}
