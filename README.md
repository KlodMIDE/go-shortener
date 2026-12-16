# Сервис сокращения URL на Go

Сервис создаёт короткие ссылки, перенаправляет по ним и показывает пользователю его историю. Для работы нужны Go 1.22 или новее и свободный порт 8080. Все зависимости входят в стандартную библиотеку Go.

## Запуск

Откройте терминал в каталоге `shortener`, где лежит `go.mod`. Выполните команды по очереди.

```sh
go test ./...
go run ./cmd/shortener
```

Сервис принимает запросы на `http://localhost:8080`. Оставьте терминал открытым. Чтобы остановить сервер, нажмите **Ctrl+C**. При перезапуске ссылки, история и ключ подписи сбрасываются.

Если в папке проекта есть файл `bin\shortener.exe`, в Windows его можно запустить без Go. Для самостоятельной сборки в PowerShell выполните `go build -o .\bin\shortener.exe ./cmd/shortener`.

## Первая ссылка за три запроса

Откройте второе окно PowerShell. Все три запроса выполните в этом окне, чтобы сохранить переменные и cookie.

**1. Сократите адрес.** Параметр `-SessionVariable visitor` сохраняет cookie в переменной `$visitor`.

```powershell
$base = 'http://localhost:8080'
$body = @{ url = 'https://example.com/some/long/path' } | ConvertTo-Json
$created = Invoke-RestMethod -Method Post -Uri "$base/api/shorten" -ContentType 'application/json' -Body $body -SessionVariable visitor
$created.result
```

При первом успешном запросе после запуска сервер вернёт статус `201 Created` и JSON

```json
{"result":"http://localhost:8080/1"}
```

**2. Проверьте переход.** Команда выводит заголовки ответа. Без флага `-L` curl останавливается на редиректе и не запрашивает внешний сайт.

```powershell
curl.exe -sS -D - -o NUL $created.result
```

Ожидаются статус `307 Temporary Redirect` и заголовок `Location: https://example.com/some/long/path`.

**3. Получите свою историю.** Передайте сохранённую сессию из первого запроса.

```powershell
$history = Invoke-RestMethod -Uri "$base/api/user/urls" -WebSession $visitor
$history | Format-Table short_url, original_url
```

Сервер возвращает JSON-массив. После одной операции в нём будет одна запись.

```json
[
  {
    "short_url": "http://localhost:8080/1",
    "original_url": "https://example.com/some/long/path"
  }
]
```

## Дополнительные проверки

Выполните команды без сохранённой сессии. Последовательно ожидаются статусы `204`, `401`, `204` и `404`.

```powershell
curl.exe -i "$base/api/user/urls"
curl.exe -i -H 'Cookie: user_id=' "$base/api/user/urls"
curl.exe -i -H 'Cookie: user_id=other:wrong' "$base/api/user/urls"
curl.exe -i "$base/unknown-id"
```

| Метод и путь | Успех | Другие ответы |
| --- | --- | --- |
| `POST /api/shorten` | `201` и поле `result` | `400` при ошибке JSON или URL, `413` при размере тела свыше 64 КиБ |
| `GET /{id}` | `307` и исходный URL в заголовке `Location` | `404` для неизвестного ID |
| `GET /api/user/urls` | `200` и список пар `short_url`, `original_url` | `204` при пустой истории, `401` при нарушении формата cookie |

Для сокращения передавайте абсолютный URL с `http://` или `https://`. Для доступа к одной истории используйте одну cookie `user_id` и один адрес сервера. При отсутствии cookie или неверной подписи сервис создаёт нового пользователя. По короткой ссылке может перейти любой, кто её знает.

## Код и тесты

| Каталог | Назначение |
| --- | --- |
| `cmd/shortener` | Запуск HTTP-сервера и генерация ключа |
| `internal/app` | Маршруты, проверка ввода, ответы и тесты HTTP через `httptest` |
| `internal/auth` | Создание и проверка cookie с HMAC-SHA256 |
| `internal/storage` | Хранение ссылок и истории в памяти, проверка параллельного доступа |

Команда `go test -v ./...` покажет названия тестов и результаты. Для статической проверки выполните `go vet ./...`. Дополнительно можно запустить `go test -race ./...`, если в среде настроены cgo и совместимый компилятор C.

В [подробном описании](ОПИСАНИЕ.txt) разобраны обработка запросов, подпись cookie, распределение ссылок между пользователями и проверка требований задания.
