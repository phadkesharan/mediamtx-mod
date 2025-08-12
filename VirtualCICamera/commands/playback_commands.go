package commands

const (
	PLYBCK_SRCH_DAY = "PLYBCK_SRCH_DAY"
	GET_PLY_STRM_ID = "GET_PLY_STRM_ID"
	PLY_RCD_STRM    = "PLY_RCD_STRM"
)

func initMockTimeLines(mockTimeLines *[180]byte) {
	for i := range *mockTimeLines {
		(*mockTimeLines)[i] = 0xFF
	}
}

func GetMockTimeLines() string {
	var mockTimeLines = [180]byte{}
	initMockTimeLines(&mockTimeLines)
	return string(mockTimeLines[:])
}
