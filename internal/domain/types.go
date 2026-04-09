package domain

type User struct {
	Id   int64
	Name string
}

type Debt struct {
	UserId      int64
	Name        string
	TotalAmount int64
	TotalPaid   int64
	State       string
	Description string
}

type Task struct {
	Id          int64
	Name        string
	Deadline    string
	status      string
	Description string
}
