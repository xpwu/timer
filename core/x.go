package core

// UnixTimeSecond unix 时间戳  unit: s
type UnixTimeSecond = int64

type TaskType byte

const (
	Invalid TaskType = iota
	FixedType
	TickerType
	DelayType
)

func (t TaskType) String() string {
	switch t {
	case FixedType:
		return "fixed"
	case DelayType:
		return "delay"
	}

	return "<unknown>"
}

type TaskId struct {
	Type TaskType
	Id   string
}

type Task struct {
	TaskId
	Data []byte
}
