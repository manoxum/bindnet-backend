package vouchers

import "errors"

// ErrInvalid cobre tanto "codigo nao existe" quanto "ja foi usado, revogado
// ou passou da validade" de proposito - devolver mensagens diferentes daria a
// quem tenta codigos ao acaso um oraculo para distinguir os casos.
var ErrInvalid = errors.New("codigo de voucher invalido ou ja utilizado")

// ErrNotSpent: o codigo serve, mas usa-lo agora nao daria nada; fica por gastar.
var ErrNotSpent = errors.New("o voucher não foi gasto")
