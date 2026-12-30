# Despliegue

Cómo poner Factorum en un servidor: con Docker Compose, en EasyPanel (o Coolify, Dokploy, Portainer), junto a Arcanum o sin servidor, por consola. La **[Guía de instalación (PDF)](guias/factorum-guia-instalacion.pdf)** cuenta lo mismo paso a paso, con capturas.

## Lo que hace falta

- Un servidor Linux con Docker (amd64 o arm64: la imagen se publica para las dos). Cuánto equipo y qué distribución: [El servidor](#el-servidor).
- PostgreSQL. El `docker-compose.yml` del repo trae el suyo (Postgres 17).
- Dos secretos: la contraseña de la base y la **master key**, que cifra los archivos, las copias y la configuración secreta. Generalos así y guardá la master key **fuera del servidor**: sin ella no se abre nada.

```bash
openssl rand -hex 16   # FACTORUM_DB_PASSWORD
openssl rand -hex 32   # FACTORUM_MASTER_KEY
```

- Para usarlo desde afuera, un dominio con HTTPS delante (un proxy inverso: Factorum no termina TLS). La URL pública se carga después en Configuración, General. Con un solo proxy (el de EasyPanel, por ejemplo) no hay que configurar nada más; con más de uno en cadena, listalos en `FACTORUM_PROXIES` para que los límites de intentos vean la IP real.

La imagen es `ghcr.io/diegoparras/factorum`, con los tags `:latest` y `:X.Y.Z` (la versión sale del [CHANGELOG](../CHANGELOG.md)). Trae poppler (PDF), Tesseract con español (OCR) y zbar (QR de respaldo), corre sin root (usuario `factorum`), guarda todo en el volumen `/data`, escucha en el puerto `8095` y tiene su propio chequeo de salud (`factorum salud`).

### El servidor

| Para qué | Núcleos | RAM | Disco |
|---|---|---|---|
| Probarlo | 2 | 4 GB | 20 GB libres, mejor SSD |
| El uso diario de un estudio | 4 | 8 GB | Según el volumen de comprobantes (con R2, los archivos nuevos van al bucket) |

No hace falta placa de video, salvo que quieras una IA local rápida (ver [La IA en Factorum](ia.md)); Ollama necesita su propia memoria, aparte de la de esta tabla.

**Linux.** Recomendado: **Ubuntu Server 24.04 LTS** de 64 bits. También sirven Ubuntu 22.04 y 26.04, Debian 12 y 13 y cualquier otra distribución que [Docker soporte](https://docs.docker.com/engine/install/). EasyPanel pide Ubuntu, recién instalado y con 2 GB de RAM como mínimo.

**La memoria la definen las fotos.** Factorum lee un documento por núcleo a la vez: con más núcleos los lotes salen más rápido, pero también se abren más fotos juntas. Medido con la 0.11.4, sin IA:

| Qué | Núcleos | RAM de Factorum | Tiempo |
|---|---|---|---|
| En reposo (más unos 50 MB de Postgres) | 4 | 32 MB | |
| 300 PDF de ARCA | 4 | 50 MB | 6 s |
| 12 fotos de 12 megapíxeles | 2 | 1,4 GB | 70 s |
| 12 fotos de 12 megapíxeles | 4 | 2,4 GB | 36 s |

Los lotes se midieron por consola (`factorum procesar`), con las facturas de prueba y los tickets de prueba agrandados a 12 megapíxeles. Las cantidades de la primera tabla son una estimación, con margen para el sistema, Postgres y la pantalla.

Con 1 GB para Factorum, 2 núcleos y esas mismas fotos, el proceso se queda sin memoria y se corta. Si el servidor es chico, `FACTORUM_WORKERS=1` lee de a un documento: con esas fotos baja a unos 0,9 GB (medido con `procesar -workers 1`) y tarda más.

## Instalación

Requisitos: Docker.

```bash
cp .env.example .env   # completá FACTORUM_DB_PASSWORD y FACTORUM_MASTER_KEY
docker compose up -d
```

### Primera vez: el primer superadmin

Sin usuarios, Factorum genera un **código de un solo uso** y lo escribe en el log:

```bash
docker compose logs factorum | grep codigo_arranque
# o, en el contenedor:
docker compose exec factorum factorum salud
```

Entrá a **http://localhost:8095**: la pantalla muestra «Crear el primer superadmin» y pide el código, tu nombre, tu email y una contraseña (10 caracteres o más). Después, desde **Configuración**, completá la URL pública, Arcanum, los canales y el resto; desde **Usuarios**, sumá a las demás personas.

El código vale hasta que se crea el primer superadmin; si reiniciás antes, se genera otro.

Con un modelo de visión local:

```bash
docker compose --profile ia up -d
docker compose exec ollama ollama pull qwen3-vl:4b-instruct
```

Después, en Configuración, **IA (visión)**, elegí «Ollama (en tu servidor)» y el modelo de la lista (ver [Elegir la IA](ia.md#elegir-la-ia)).

Como **módulo de Arcanum**, usá el `docker-compose.factorum.yml` del repo de Arcanum (ver su DESPLIEGUE.md). Arcanum suma la pestaña "Facturas recibidas", las herramientas MCP y la constatación.

## EasyPanel

El modo compose de EasyPanel funciona, pero armar los dos servicios a mano es igual de simple y más estable.

1. **Postgres.** En el proyecto, **+ Service → Postgres**. Anotá el usuario, la contraseña, la base y el nombre interno del servicio.
2. **Factorum.** **+ Service → App**, con la imagen `ghcr.io/diegoparras/factorum:latest`.
3. **Environment**, con lo mínimo:

   ```
   FACTORUM_DATABASE_URL=postgres://USUARIO:PASSWORD@<servicio-postgres>:5432/BASE?sslmode=disable
   FACTORUM_MASTER_KEY=<openssl rand -hex 32>
   ```

   Todo lo demás se puede cargar después desde la pantalla. Lo que pongas acá **gana**: el campo aparece bloqueado con «Fijado por el servidor» (ver [Configuración](configuracion.md)).
4. **Volumes**: un volumen en `/data`. Sin R2, ahí quedan los archivos (cifrados) y las copias de la base.
5. **Domains**: el puerto `8095`, con un dominio y HTTPS.
6. **Deploy.** El código de arranque está en el log del servicio (buscá `codigo_arranque`) o en la **Consola**: `factorum salud`.

En Coolify, Dokploy o Portainer es lo mismo: un Postgres, la imagen, esas dos variables, el volumen en `/data` y el puerto `8095` detrás de HTTPS.

## Junto a Arcanum

Factorum se usa solo, pero con [Arcanum](https://github.com/diegoparras/arcanum) constata cada comprobante con ARCA, busca al emisor en la base de apócrifos, completa el rubro con el padrón, concilia contra Mis Comprobantes y arma el libro de ventas. Las dos apps se hablan en los dos sentidos:

- **De Factorum a Arcanum**: en Configuración, **Arcanum**, la URL interna (`http://arcanum:8094` en el mismo compose), la pública, una **clave de API de Arcanum** de rol `lectura` limitada a los CUITs que constatan (nunca la maestra) y el CUIT consultante. **Probar** consulta la salud de Arcanum y una lista de solo lectura.
- **De Arcanum a Factorum**: Arcanum usa `FACTORUM_URL` y `FACTORUM_TOKEN`. El token puede ser una clave creada en **Claves de API** (con «Puede abrir sesiones de la suite» si también querés el pase) o `FACTORUM_API_KEY`.
- **Sin volver a loguearse**: el pase de la suite y Lockatus se explican en [usuarios-y-roles.md](usuarios-y-roles.md#suite-escriba-de-arcanum-a-factorum-y-vuelta) y en [suite-pase.md](suite-pase.md).

El paso a paso del lado de Arcanum (la clave, el compose combinado y el menú «Factorum») está en el DESPLIEGUE.md de Arcanum, sección «Facturas recibidas: conectar Factorum».

## Actualizar

- **Compose**: `docker compose pull && docker compose up -d`.
- **EasyPanel**: **Deploy** en el servicio.

El esquema de la base se crea y se actualiza solo al arrancar. Antes de actualizar conviene una copia: `factorum copia` (o «Hacer una copia ahora» en Configuración, Copias de seguridad). Después de cada actualización, la pantalla muestra las novedades de la versión (menú, **Novedades**).

## Sin servidor: por consola

```bash
factorum procesar -xlsx compras.xlsx carpeta-con-pdfs/ facturas.zip
```

No necesita base de datos. Usa todos los núcleos.

Otros comandos del mismo binario:

| Comando | Qué hace |
|---|---|
| `factorum serve` | El servidor (es lo que corre la imagen) |
| `factorum salud` | El chequeo de salud; si falta el primer superadmin, muestra el código de arranque |
| `factorum copia` | Una copia de seguridad de la base, en el momento |
| `factorum restaurar <copia> [--confirmar]` | Verifica una copia y, con `--confirmar`, la restaura (ver [almacenamiento-y-copias.md](almacenamiento-y-copias.md#cómo-restaurar)) |
| `factorum r2 migrar` · `estado` · `migrar --liberar` | El pase de lo del disco a R2 |
| `factorum version` | La versión |

---

[Volver al índice de la documentación](README.md) · [README](../README.md)
