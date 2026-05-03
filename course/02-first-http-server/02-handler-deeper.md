# Урок 2.2. Handler глубже: query, body, JSON

> **Цель урока:** перестать отдавать клиентам «голый текст». Научиться читать данные из URL, заголовков и тела запроса, проверять их, и отдавать ответ в **JSON** — формате, на котором живёт 95% API в мире.

---

## А что такое handler-то на самом деле?

В прошлом уроке мы писали handler как **функцию** с сигнатурой:

```go
func(w http.ResponseWriter, r *http.Request)
```

Но если открыть документацию `net/http`, там написано: «handler — это любая штука, у которой есть метод `ServeHTTP(w, r)`».

Технически это интерфейс (мы про интерфейсы поговорим в Части 3, не пугайся слова):

```go
type Handler interface {
    ServeHTTP(ResponseWriter, *Request)
}
```

Любая структура с таким методом — это handler. **Функцию** с правильной сигнатурой Go умеет «обернуть» сам — это то, что делает `http.HandlerFunc`.

Зачем это знать прямо сейчас? Чтобы не пугаться, когда увидишь:

```go
mux.Handle("/users", &UsersHandler{db: db})
```

Это просто значит: «у `UsersHandler` есть метод `ServeHTTP`, поэтому он может быть handler-ом». Та же конструкция, просто более «гибкая», чем функция.

В курсе мы почти везде будем писать handler-функции — это короче и удобнее. Но знай, что под капотом это структуры.

---

## Читаем входные данные

У запроса есть **три места**, откуда мы можем достать что-то полезное:

1. **Путь** — `r.URL.Path`.
2. **Query-параметры** — `r.URL.Query()` (то, что после `?` в URL).
3. **Заголовки** — `r.Header`.
4. **Тело** — `r.Body` (для `POST`, `PUT`).

Разберём по порядку.

### Query-параметры

URL вида `/hello?name=Vlad&age=15`. Достаём:

```go
func helloHandler(w http.ResponseWriter, r *http.Request) {
    q := r.URL.Query()       // тип: url.Values, по сути map[string][]string
    name := q.Get("name")    // "Vlad"
    age := q.Get("age")      // "15" — строка! не число
    fmt.Fprintf(w, "name=%s, age=%s\n", name, age)
}
```

**Важная деталь:** `q.Get("...")` возвращает **строку**. Если хочешь число — парси через `strconv.Atoi`:

```go
ageStr := q.Get("age")
age, err := strconv.Atoi(ageStr)
if err != nil {
    http.Error(w, "age must be a number", http.StatusBadRequest)
    return
}
```

Если параметр не передан — `q.Get` вернёт пустую строку `""`. Сам решай, считать это ошибкой или подставить дефолт.

### Заголовки

```go
auth := r.Header.Get("Authorization")
ua := r.Header.Get("User-Agent")
```

Тут всё просто — мапа со строковыми ключами. Самые частые заголовки:

| Заголовок         | Зачем                                  |
| ----------------- | -------------------------------------- |
| `Authorization`   | токен/логин-пароль для авторизации     |
| `Content-Type`    | какой формат у тела (`application/json`)|
| `User-Agent`      | кто вызывает (браузер, мобильное app...)|
| `X-Request-ID`    | id запроса (для трассировки в логах)    |

### Тело запроса (POST/PUT)

Обычно тело приходит в формате JSON. Структура примерно такая:

```http
POST /users HTTP/1.1
Content-Type: application/json
Content-Length: 27

{"name": "Vlad", "age": 15}
```

Чтобы это прочитать в Go, описываем структуру и **декодируем**:

```go
type CreateUserRequest struct {
    Name string `json:"name"`
    Age  int    `json:"age"`
}

func createUserHandler(w http.ResponseWriter, r *http.Request) {
    var req CreateUserRequest
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        http.Error(w, "invalid json", http.StatusBadRequest)
        return
    }
    fmt.Fprintf(w, "got user: name=%s age=%d\n", req.Name, req.Age)
}
```

Что тут нового:

- `json:"name"` после поля — это **тег**. Он говорит JSON-декодеру: «поле `Name` соответствует ключу `"name"` в JSON». Без тега Go попытается искать ключ `"Name"` (с большой буквы) — это не то, что присылают клиенты.
- `json.NewDecoder(r.Body).Decode(&req)` — читает поток из `r.Body` и кладёт в `req`. **Передаём указатель** — иначе функция модифицировала бы копию (помнишь Часть 1.4?).
- Если JSON битый — вернётся ошибка.

---

## Отдаём JSON

Чтобы ответ был JSON, надо:
1. Поставить заголовок `Content-Type: application/json`.
2. Сериализовать структуру через `json.NewEncoder(w).Encode(...)`.

```go
type PingResponse struct {
    Status string `json:"status"`
    Time   string `json:"time"`
}

func pingHandler(w http.ResponseWriter, r *http.Request) {
    resp := PingResponse{
        Status: "ok",
        Time:   time.Now().Format(time.RFC3339),
    }

    w.Header().Set("Content-Type", "application/json")
    if err := json.NewEncoder(w).Encode(resp); err != nil {
        log.Printf("encode error: %v", err)
    }
}
```

Запрос:

```bash
curl http://localhost:8080/ping
# {"status":"ok","time":"2026-05-03T15:42:00+03:00"}
```

> Чтобы JSON печатался **с отступами** (для отладки), можно установить через `enc := json.NewEncoder(w); enc.SetIndent("", "  "); enc.Encode(resp)`. В реальном API так обычно не делают — экономят байты.

---

## Статус-коды и ошибки

По умолчанию ответ уходит со статусом `200 OK`. Если что-то пошло не так — ставь правильный код. **Очень важно**: сначала заголовки и статус, потом тело.

```go
w.Header().Set("Content-Type", "application/json")
w.WriteHeader(http.StatusBadRequest) // 400
json.NewEncoder(w).Encode(map[string]string{"error": "invalid input"})
```

Готовый хелпер для простых случаев — `http.Error`:

```go
http.Error(w, "user not found", http.StatusNotFound) // 404
```

Он сам ставит `Content-Type: text/plain` и пишет тело. Удобно для текстовых ошибок, но для нормального API **лучше отдавать JSON** — клиенту удобнее парсить.

### Самые частые статус-коды

| Код | Константа в Go                    | Когда                                 |
| --- | ---------------------------------- | ------------------------------------- |
| 200 | `http.StatusOK`                   | всё ок, отдаю результат               |
| 201 | `http.StatusCreated`              | создал новую сущность (POST)          |
| 204 | `http.StatusNoContent`            | удалил, тела нет                      |
| 400 | `http.StatusBadRequest`           | клиент прислал кривые данные          |
| 401 | `http.StatusUnauthorized`         | надо авторизоваться                   |
| 403 | `http.StatusForbidden`            | авторизован, но прав нет              |
| 404 | `http.StatusNotFound`             | ресурса нет                           |
| 405 | `http.StatusMethodNotAllowed`     | метод не подходит (POST там, где GET) |
| 500 | `http.StatusInternalServerError`  | сервер упал внутри                    |

Используй **константы** из пакета `net/http`, а не магические числа. Читать чужой код будет проще: `http.StatusCreated` понятнее, чем `201`.

---

## Полный пример: ручка `/echo`

Соберём всё, что выучили, в одну ручку:

- метод `POST`,
- тело — JSON `{"message": "..."}`,
- ответ — JSON `{"echo": "<тоже самое>"}`,
- если JSON битый — `400`.

```go
type EchoRequest struct {
    Message string `json:"message"`
}

type EchoResponse struct {
    Echo string `json:"echo"`
}

func echoHandler(w http.ResponseWriter, r *http.Request) {
    if r.Method != http.MethodPost {
        http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
        return
    }

    var req EchoRequest
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        http.Error(w, "invalid json", http.StatusBadRequest)
        return
    }
    if req.Message == "" {
        http.Error(w, "message is required", http.StatusBadRequest)
        return
    }

    resp := EchoResponse{Echo: req.Message}

    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(http.StatusOK)
    if err := json.NewEncoder(w).Encode(resp); err != nil {
        log.Printf("encode error: %v", err)
    }
}
```

Проверка:

```bash
curl -X POST http://localhost:8080/echo \
  -H "Content-Type: application/json" \
  -d '{"message": "hello!"}'

# {"echo":"hello!"}
```

Заметь, как много кода уходит на «проверки» (метод, JSON, валидация поля). В следующем уроке мы возьмём `chi` — он часть этих проверок снимет с нас.

---

## ✅ Что должно остаться в голове

- Handler — это «что-то с методом `ServeHTTP`». Чаще всего — обычная функция.
- Query: `r.URL.Query().Get("name")` — всегда строка, при необходимости парси.
- Заголовки: `r.Header.Get("Authorization")`.
- Тело JSON: `json.NewDecoder(r.Body).Decode(&req)` — **указатель** на структуру.
- Ответ JSON: `Content-Type: application/json` + `json.NewEncoder(w).Encode(resp)`.
- Статус-код — **до** тела. Используй константы `http.StatusXxx`, а не числа.
- Тег `json:"name"` обязателен, иначе ключи пишутся с большой буквы.

---

## 🛠 Мини-задание

В `course/playground/` создай папку `server02` с `main.go`. Сделай **четыре ручки**:

### 1. `GET /hello?name=Vlad`

Возвращает JSON:

```json
{"greeting": "Hello, Vlad!"}
```

Если параметр `name` пустой — `400 Bad Request` с JSON `{"error": "name is required"}`.

### 2. `GET /sum?a=2&b=3`

Возвращает JSON:

```json
{"a": 2, "b": 3, "result": 5}
```

Если `a` или `b` не парсятся в число — `400 Bad Request`. Используй `strconv.Atoi`.

### 3. `POST /echo`

Тело — JSON `{"message": "..."}`, ответ — `{"echo": "..."}`.
- Если метод не `POST` — `405`.
- Если JSON битый — `400`.
- Если `message` пустой — `400`.

### 4. `GET /headers`

Возвращает JSON со всеми **заголовками запроса**:

```json
{
  "User-Agent": "curl/8.0.0",
  "Accept": "*/*"
}
```

Подсказка: `r.Header` — это `http.Header`, а это по сути `map[string][]string`. Чтобы превратить в простой `map[string]string`, бери первый элемент каждого слайса:

```go
flat := make(map[string]string)
for k, v := range r.Header {
    if len(v) > 0 {
        flat[k] = v[0]
    }
}
```

### Дополнительно

Заведи в коде **функцию-помощник** `writeJSON(w, status int, v any)`, которая принимает статус и любое значение, ставит `Content-Type`, статус и кодирует JSON. Это уберёт повторяющийся код из всех handler-ов.

```go
func writeJSON(w http.ResponseWriter, status int, v any) {
    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(status)
    if err := json.NewEncoder(w).Encode(v); err != nil {
        log.Printf("encode: %v", err)
    }
}
```

И аналогичный `writeError(w, status int, message string)` для ошибок.

После рефакторинга handler-ы должны выглядеть короче и читаться легче. Это — первый шаг к нормальной архитектуре, которую разберём в Части 3.

---

В следующем уроке знакомимся с **`chi`**. Узнаем, почему `net/http` сам по себе неудобен для серьёзного API, и как `chi` снимает с нас рутину.

→ [Урок 2.3. Маршрутизатор chi](./03-chi-router.md)
