//go:build !darwin || ios

package mainwin

func defaultVideoThumbLoader() VideoThumbLoader {
	return nil
}
