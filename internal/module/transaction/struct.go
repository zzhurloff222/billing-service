package transaction

type DirectionType string

var (
	In  DirectionType = "in"
	Out DirectionType = "out"
)

type TransactionType string

var (
	Credit  TransactionType = "credit"
	Reserve TransactionType = "reserve"
	Confirm TransactionType = "confirm"
	Cancel  TransactionType = "cancel"
)

type Transaction struct {
	
}