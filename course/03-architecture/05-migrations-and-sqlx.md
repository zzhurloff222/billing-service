# Урок 3.5. Миграции (`goose`) и `sqlx`

> **Цель урока:** разобрать, как `billing-service` управляет схемой БД (миграции через `goose`) и как из Go удобно читать/писать SQL (через `sqlx`). После урока ты сможешь без помощи добавить ручку, которая лезет в реальную таблицу. А именно это нам и понадобится в 3.6.

---

## Часть 1. Миграции

### Что такое миграция и зачем они нужны

Без миграций историей схемы БД управляют так: «зашёл в `psql` руками, написал `CREATE TABLE`, дальше как-нибудь». Звучит ок, пока ты один на ноутбуке. На реальном проекте — катастрофа:

- На проде, на стейдже, у каждого разработчика — **своя** база. Если ты создал таблицу руками только у себя — у других её нет.
- Какие-то изменения уже внесены, какие-то нет — через месяц никто не помнит, **какая** версия схемы где живёт.
- Если завтра нужно откатить релиз, ты должен **точно** знать, какие изменения откатывать.

**Миграции** решают это так: каждое изменение схемы — отдельный SQL-файл с **номером**. Файлы лежат в репозитории. Утилита смотрит, какие миграции уже применены к этой базе, и применяет недостающие. Если все применены — ничего не делает.

> **Аналогия.** Миграции — это git для БД. Каждый коммит описывает изменение, история линейная, откатить можно куда угодно.

### `goose` — миграционная утилита для Go

В `billing-service` используется [`goose`](https://github.com/pressly/goose). Причины простые:

- Маленький, без лишних зависимостей.
- Файлы миграций — обычный SQL, никаких DSL.
- Может встраиваться **прямо в бинарник** через `embed.FS` — миграции едут вместе с приложением.

### Как выглядит миграция

Открой `migrations/00001_initial_schema.sql`. Разберём по частям.

```sql
-- +goose Up

CREATE TABLE reservations (
    id          BIGSERIAL      PRIMARY KEY,
    user_id     BIGINT         NOT NULL,
    ...
);

CREATE TABLE balances (
    user_id          BIGINT         NOT NULL PRIMARY KEY,
    amount           DECIMAL(18, 2) NOT NULL DEFAULT 0 CHECK (amount >= 0),
    ...
);

CREATE TABLE transactions (
    id          BIGSERIAL      PRIMARY KEY,
    user_id     BIGINT         NOT NULL,
    type        VARCHAR(16)    NOT NULL,
    direction   VARCHAR(4)     NOT NULL,
    amount      DECIMAL(18, 2) NOT NULL,
    description TEXT           NOT NULL DEFAULT '',
    service_id  BIGINT,
    order_id    BIGINT,
    created_at  TIMESTAMP      NOT NULL DEFAULT NOW(),
    ...
);

CREATE INDEX idx_transactions_user_id ON transactions (user_id);
CREATE INDEX idx_reservations_user_id ON reservations (user_id);

-- +goose Down

DROP TABLE IF EXISTS transactions;
DROP TABLE IF EXISTS balances;
DROP TABLE IF EXISTS reservations;
```

Что важно:

- `-- +goose Up` и `-- +goose Down` — **директивы для goose**. Это специальные комментарии (на самом деле — обычный SQL-коммент, но goose их распознаёт).
  - `Up` — что выполнить **при применении** миграции (вперёд).
  - `Down` — что выполнить **при откате** (назад).
- Имя файла **обязательно** начинается с номера: `00001_`, `00002_`, и так далее. Goose берёт миграции по порядку и применяет.
- В одной миграции может быть **много** SQL-команд. Goose выполнит их в одной транзакции (если не запрещено явно).

### Что внутри этой конкретной миграции

| Таблица            | Зачем                                                              |
| ------------------ | ------------------------------------------------------------------ |
| `balances`         | сколько денег у пользователя и сколько из них зарезервировано     |
| `reservations`     | резервы под конкретные заказы (статусы: `active/confirmed/cancelled`) |
| `transactions`     | история всех операций (что произошло и когда)                     |

В `transactions` есть колонки `type` и `direction` с **жёсткими ограничениями** через `CHECK`:

```sql
CONSTRAINT transactions_type_check      CHECK (type IN ('credit', 'reserve', 'confirm', 'cancel')),
CONSTRAINT transactions_direction_check CHECK (direction IN ('in', 'out'))
```

Это совпадает с тем, что мы видели в `internal/module/transaction/struct.go`:

```go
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
```

Видишь? **Типы в Go и значения в БД синхронизированы.** Это типичная картина: домен один, описывается дважды — один раз как Go-типы, второй раз как ограничения в БД.

### Как миграции попадают в бинарник

Открой `migrations/embed.go`. Он короткий:

```go
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
```

Что тут происходит:

- `//go:embed *.sql` — это специальный комментарий-директива. **Без него `embed` не сработает.** Он говорит компилятору: «возьми все `.sql`-файлы из этой папки и впиши их прямо в бинарник».
- `var FS embed.FS` — переменная, через которую к этим файлам можно обращаться из Go-кода.

В итоге `migrations.FS` — это «виртуальная файловая система» внутри бинарника. Goose умеет с ней работать.

### Как миграции запускаются при старте

Открой `internal/migrate/migrate.go`:

```1:21:internal/migrate/migrate.go
package migrate

import (
	"database/sql"
	"fmt"

	"billing-service/migrations"

	"github.com/pressly/goose/v3"
)

func Up(db *sql.DB) error {
	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("goose set dialect: %w", err)
	}
	if err := goose.Up(db, "."); err != nil {
		return fmt.Errorf("goose up: %w", err)
	}
	return nil
}
```

И в `internal/service/service.go`:

```46:50:internal/service/service.go
	log.Info("running database migrations...")
	if err = migrate.Up(srv.conn.DB); err != nil {
		return nil, fmt.Errorf("migrations: %w", err)
	}
	log.Info("migrations done")
```

Что происходит при каждом старте сервиса:

1. Сервис подключается к БД.
2. Зовёт `migrate.Up(db)`.
3. `goose` смотрит в **специальную таблицу** `goose_db_version` (создаёт сам, если её нет): «какая последняя применённая миграция?».
4. Сравнивает с тем, что лежит во встроенной `migrations.FS`.
5. Применяет недостающие — в нашем случае при первом старте это будет миграция `00001_initial_schema.sql`.
6. Если все применены — ничего не делает, сервис продолжает старт.

Это и есть «миграции на старте». Очень удобно: не надо помнить о них отдельно — задеплоил приложение, БД сама подтянулась.

> Иногда так делать **не любят** (если миграции долгие — старт затягивается, если миграция уронит — приложение не поднимется). В крупных продах миграции запускают отдельным шагом в CI/CD. Но в учебном проекте — сойдёт.

---

## Часть 2. `sqlx`

### Что такое `sqlx` и зачем он поверх `database/sql`

В Go в стандартной библиотеке есть пакет `database/sql`. Он умеет всё, но его API — **очень многословный**: чтобы достать один объект из БД, нужно писать `Scan` руками для каждой колонки. На пятой ручке надоедает.

**`sqlx`** — это лёгкая обёртка поверх `database/sql`, которая:

- Сама раскладывает результат запроса в **структуру** (по тегам `db:"..."`).
- Позволяет одной строкой достать одну запись, или сразу слайс записей.
- Никаких новых концепций — просто короче.

Открой `internal/service/service.go`:

```go
import (
    "github.com/jmoiron/sqlx"
    _ "github.com/lib/pq"
)
```

Два импорта:
- `sqlx` — сам пакет.
- `_ "github.com/lib/pq"` — драйвер PostgreSQL. Подчёркивание `_` означает «импортировать ради побочных эффектов» — драйвер сам себя регистрирует, ничего из него вызывать не нужно.

И открытие соединения:

```35:40:internal/service/service.go
	if srv.conn, err = sqlx.Open("postgres", cfg.Postgres.DSN); err != nil {
		return nil, fmt.Errorf("opening postgres connection: %w", err)
	}
	srv.conn.SetMaxIdleConns(cfg.Postgres.MaxIdleConns)
	srv.conn.SetMaxOpenConns(cfg.Postgres.MaxOpenConns)
	srv.conn.SetConnMaxLifetime(cfg.Postgres.ConnMaxLifetime)
```

Что замечаем:
- `sqlx.Open("postgres", dsn)` — открывает соединение. **На самом деле** не открывает физический коннект сразу — только при первом запросе. Поэтому ниже важная строка — `srv.conn.Ping()`, которая реально проверяет, что БД отвечает.
- `SetMaxIdleConns / SetMaxOpenConns / SetConnMaxLifetime` — настройки пула соединений. Не одно соединение, а **пул**. Об этом — отдельно ниже.

### Что такое DSN

`DSN` (Data Source Name) — строка-адрес БД. Для PostgreSQL выглядит так:

```text
postgres://billing:billing@localhost:5432/billing?sslmode=disable
```

Расшифровка:
- `postgres://` — драйвер.
- `billing:billing` — логин:пароль.
- `localhost:5432` — хост и порт.
- `/billing` — имя базы данных.
- `?sslmode=disable` — отключённое SSL (на локалке норм; на проде включают).

В нашем проекте DSN передаётся через флаг `--postgres-dsn` или переменную окружения `POSTGRES_DSN` (см. `cmd/billing/action/action.go`).

### Что такое пул соединений

«Соединение с БД» — ресурс не бесплатный. Открывать его на каждый HTTP-запрос — дорого. Поэтому Go держит **пул** уже открытых соединений. Когда нужно — берёшь из пула, отработал — вернул.

| Параметр                | Что значит                                                       |
| ----------------------- | ---------------------------------------------------------------- |
| `SetMaxOpenConns(N)`    | макс. одновременно открытых соединений                            |
| `SetMaxIdleConns(N)`    | сколько «простаивающих» соединений держать в пуле                 |
| `SetConnMaxLifetime(d)` | через сколько закрывать соединение и брать новое (помогает при сетевых сбоях) |

Тебе сейчас не нужно крутить эти числа — в проекте уже разумные значения. Просто понимай, что **пул есть**.

### Основные методы `sqlx`

Их немного. Запомни эти четыре — на 90% случаев хватит.

#### 1. `Get` — взять **одну** запись

```go
type Balance struct {
    UserID int64   `db:"user_id"`
    Amount float64 `db:"amount"`
}

var b Balance
err := db.GetContext(ctx, &b, "SELECT user_id, amount FROM balances WHERE user_id = $1", userID)
```

- **Передаём указатель** на структуру, чтобы `sqlx` записал туда данные.
- Теги `db:"user_id"` сопоставляют поля Go с колонками таблицы.
- Если запись не нашлась — вернётся ошибка `sql.ErrNoRows`. Это **нормальная** ситуация, не «ой, БД упала».

Проверка отсутствия записи:

```go
import "errors"
import "database/sql"

err := db.GetContext(ctx, &b, "...", userID)
if errors.Is(err, sql.ErrNoRows) {
    return nil, fmt.Errorf("balance for user %d: %w", userID, ErrNotFound)
}
if err != nil {
    return nil, fmt.Errorf("get balance: %w", err)
}
```

#### 2. `Select` — взять **много** записей

```go
var txs []Transaction
err := db.SelectContext(ctx, &txs, "SELECT * FROM transactions WHERE user_id = $1 ORDER BY id DESC", userID)
```

Передаём указатель на **слайс** — туда положатся все записи. Если ничего не нашлось — слайс будет пустым, **не** будет ошибки.

#### 3. `Exec` — выполнить запрос **без результата**

```go
res, err := db.ExecContext(ctx,
    "UPDATE balances SET amount = amount + $1 WHERE user_id = $2",
    amount, userID,
)
if err != nil {
    return fmt.Errorf("update balance: %w", err)
}
n, _ := res.RowsAffected()
if n == 0 {
    return ErrNotFound
}
```

Используется для `UPDATE` и `DELETE`. Через `RowsAffected()` можно проверить, сколько строк затронуто (и понять, было ли что обновлять).

#### 4. `QueryRowx + Scan` — для `INSERT ... RETURNING`

PostgreSQL умеет возвращать сгенерированный `id` прямо из `INSERT`:

```go
var id int64
err := db.QueryRowxContext(ctx,
    "INSERT INTO transactions (user_id, type, direction, amount) VALUES ($1, $2, $3, $4) RETURNING id",
    userID, txType, direction, amount,
).Scan(&id)
```

`Scan(&id)` — кладёт значение из вернувшейся строки в переменную.

### Параметры — `$1`, `$2`, никогда `fmt.Sprintf`

Постгрес использует `$1`, `$2` для параметров (другие БД — `?`). Параметры — это **отдельные значения**, не кусок SQL.

❌ **Не делай так — это SQL-инъекция:**

```go
// КАТАСТРОФА
query := fmt.Sprintf("SELECT * FROM users WHERE name = '%s'", userInput)
db.QueryxContext(ctx, query)
```

Если `userInput` будет `'; DROP TABLE users; --` — у тебя проблемы.

✅ **Так нужно:**

```go
db.SelectContext(ctx, &users, "SELECT * FROM users WHERE name = $1", userInput)
```

Здесь `$1` — заглушка, и постгрес сам подставит значение **безопасно**, как параметр, а не как кусок SQL.

> Это правило — **самое важное** во всей работе с БД. Раз и навсегда: значения — только через параметры.

### Контексты

Заметил `ctx` в каждом вызове? `context.Context` — это «канал отмены»: «прекращай, мне больше не надо». Его передают по всему стеку: `handler` → `module` → `sqlx`.

Зачем: если клиент закрыл соединение, или превышен таймаут — все нижние слои узнают и **отменят** свои операции, освободив ресурсы. Это и есть «не висеть, когда уже никому не нужно».

В handler контекст приходит готовый из `r.Context()`. Дальше его прокидываем во все вызовы.

---

## ✅ Что должно остаться в голове

### Миграции

- Миграция = SQL-файл с `+goose Up` / `+goose Down`. Имя начинается с порядкового номера.
- Goose сам ведёт счёт применённых миграций в служебной таблице.
- В `billing-service` миграции **встроены в бинарник** через `//go:embed`.
- Запускаются автоматически при старте сервиса.

### sqlx

- `Get` — одна запись, `Select` — много, `Exec` — без результата, `QueryRowx + Scan` — с возвратом значения (`RETURNING`).
- Теги структур: `db:"column_name"`.
- Параметры в SQL — **только** через `$1`, `$2`. Никогда не подставлять руками строкой.
- Все операции делаем через `...Context` и прокидываем `ctx` сверху вниз.
- Соединения живут в **пуле**, настраивается через `SetMaxOpenConns` и т.д.

---

## 🛠 Мини-задание

Без написания нового кода — упражнение на понимание.

### 1. Прочитай миграцию

Открой `migrations/00001_initial_schema.sql` ещё раз. Ответь себе:

- Какие три таблицы создаются?
- Какие колонки помечены `NOT NULL`? Что это значит?
- Что делает `CHECK (amount > 0)`?
- Что делает `REFERENCES reservations(id) ON DELETE SET NULL`?
- Зачем нужны `idx_transactions_user_id` и `idx_reservations_user_id`?

Если не знаешь хотя бы часть — погугли. Это база, без неё дальше тяжело.

### 2. Маппинг таблицы на структуру Go

Возьми таблицу `transactions`. Распиши на бумаге, как должна выглядеть структура `Transaction` в Go:

```go
type Transaction struct {
    ID          int64                      `db:"id"`
    UserID      int64                      `db:"user_id"`
    Type        TransactionType            `db:"type"`
    Direction   DirectionType              `db:"direction"`
    Amount      ?                          `db:"amount"`         // какой Go-тип?
    Description string                     `db:"description"`
    ServiceID   ?                          `db:"service_id"`     // какой Go-тип? колонка nullable
    OrderID     ?                          `db:"order_id"`       // какой Go-тип?
    CreatedAt   time.Time                  `db:"created_at"`
}
```

Подумай, какие Go-типы лучше выбрать для `Amount`, `ServiceID`, `OrderID`. Подсказка: для **nullable** колонок есть пакет `database/sql` со специальными типами вроде `sql.NullInt64`. А для денег `DECIMAL(18, 2)` — обычно используют `string` или `float64`, или специальные библиотеки. **Над чем стоит подумать:** «потеряется ли точность, если использовать float?». Это важный вопрос для денежных приложений. Подумай и сформируй своё мнение.

В уроке 3.6 мы вместе соберём финальную версию структуры — поэтому сейчас твоя задача **не угадать «правильный ответ», а подумать**.

### 3. Безопасный запрос

Напиши на бумаге **правильный** запрос для:

> «Достань все транзакции пользователя с заданным `userID`, отсортированные по `created_at` от новых к старым».

Шаблон:

```go
err := db.SelectContext(ctx, &txs, "...", userID)
```

Запиши SQL-строку. Если в ней есть подстановка значения — оно должно быть **только** через `$1`.

---

В следующем уроке — **большая практика**: собираем всё в `billing-service`. Пишем модуль `transaction` целиком (методы + структуры), добавляем ручку `GET /users/{user_id}/transactions`, и впервые видим, как наша работа возвращается реальным `curl`-ом из настоящего проекта.

→ Урок 3.6. Большая практика: список транзакций пользователя *(скоро)*
