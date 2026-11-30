package constlocal

const (
	signUpTypeEmail = `email
query`
	signUpTypeGoogle = `google
query`
)

func SignUpType(google bool) string {
	if google {
		return signUpTypeGoogle
	}
	return signUpTypeEmail
}

func EmailSignUpType() string {
	return signUpTypeEmail
}

const (
	leftKind = `left
query`
	rightKind = `right
query`
)

func LeftKind() string  { return leftKind }
func RightKind() string { return rightKind }

const (
	groupShared = `shared
query`
	groupOwned = `owned
query`
)

var groupValue = groupShared

func GroupOwned() string { return groupOwned }

const separateKind = /* want "constant separateKind is used only by function SeparateKind" */ `separate
query`

func SeparateKind() string { return separateKind }
