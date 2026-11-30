-- 0.11.4: la cuenta queda atada a la identidad de Lockatus, y la contraseña temporal vence.
--
-- La primera vez que alguien entra con Lockatus se anota quién es para el proveedor (emisor y sub).
-- Desde ahí esa cuenta solo la abre esa identidad: si después otra persona consigue ese email en el
-- proveedor (lo cambia, o se recicla la dirección), no entra a la cuenta de la anterior.
ALTER TABLE usuarios
  ADD COLUMN oidc_emisor text,
  ADD COLUMN oidc_sub    text,
  ADD COLUMN clave_desde timestamptz;  -- cuándo se puso la contraseña actual (para vencer la temporal)

UPDATE usuarios SET clave_desde = actualizado WHERE clave_hash IS NOT NULL;
