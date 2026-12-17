package customers

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

const DuplicatePhoneMessage = "Bu telefon numarası bu işletmede zaten kayıtlı"

func IsDuplicatePhone(err error) bool {
	var dbError *pgconn.PgError
	return errors.As(err, &dbError) && dbError.Code == "23505" &&
		dbError.ConstraintName == "customers_active_phone_unique"
}
