-- Permite montos positivos (ganancia) o negativos (pérdida) únicamente para ajuste_cambiario,
-- manteniendo la restricción estricta de amount > 0 para ingreso, gasto y transferencia.
ALTER TABLE transactions DROP CONSTRAINT transactions_amount_check;
ALTER TABLE transactions ADD CONSTRAINT transactions_amount_check
    CHECK (
        (type = 'ajuste_cambiario' AND amount <> 0)
        OR (type <> 'ajuste_cambiario' AND amount > 0)
    );
