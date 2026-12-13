# toncenter-action-type

Генерирует JSON Schema полных Actions из `ton-indexer`:
общие поля, конкретное значение `type` и соответствующий `details`.

## Структура

- `cmd/generate-actions/main.go` — точка входа генератора.
- `internal/app/run.go` — аргументы командной строки и вывод.
- `internal/actions/actions.go` — список Actions и определение типов `details` через `ParseRawAction`.
- `internal/actions/schema.go` — `Generator`, его конструктор и сборка схем.
- `internal/actions/nullable.go` — обработка `null` и ссылки на общие служебные типы.

## Требования

Go 1.27.4 или новее, GNU Make, Git и авторизованный GitHub CLI (`gh`).

```sh
make deps
```

## Запуск

```sh
make run
```

Или напрямую:

```sh
go run ./cmd/generate-actions
```

В каталоге `schemas/` создаются общие схемы и по одному файлу `<action>.schema.json`:

```text
schemas/
  common.schema.json
  common_types.schema.json
  jetton_transfer.schema.json
  ton_transfer.schema.json
  unknown.schema.json
  ...
```

Другой каталог можно указать флагом `-output`:

```sh
go run ./cmd/generate-actions -output /path/to/schemas
```

Повторный запуск перезаписывает соответствующие файлы схем. В текущей
версии создаются 96 файлов Actions, `common.schema.json` с общими полями
и `common_types.schema.json` со служебными типами.
Из 96 имён после раскрытия `ActionTypeShortcuts` парсер поддерживает 95. Для
`coffee_mev_protect_failed_swap` он попадает в ветку `default` и возвращает
`raw_action` и ошибку в `details`. Генератор пропускает этот тип с сообщением
в stderr. Ещё одна схема создаётся для имени ответа `extra_currency_transfer`.
`unknown` поддерживается, его `details` — пустой объект.

## JSON Schema

Программа передаёт все ключи `models.ActionTypeShortcuts` в
`ExpandActionTypeShortcuts`, которая раскрывает группы и версии и убирает
дубли. Обрабатываются все группы, включая те, которые не входят в `latest`.
Для каждого названия вызывается `ParseRawAction` с `RawAction{Type: name}`.
Через reflection определяется тип полученного `details`.

Используется JSON Schema Draft 2020-12. Библиотека `invopop/jsonschema`
извлекает поля, JSON-имена, вложенные структуры и обязательность полей.
`omitempty` исключает поле из `required` и убирает разрешение на `null`,
если Go опускает единственное значение, которое могло бы его дать. Например,
`parent_gasless_action` может отсутствовать, а обязательный `trace_id` может
равняться `null`. Указатель на карту с `omitempty` по-прежнему может передать
`null`, если указатель задан, а карта внутри равна `nil`. Для типов TON с
собственной сериализацией учитывается JSON-представление. Например,
`finality` и поля `lt` передаются строками.

Общие поля берутся из `models.Action` и сохраняются как `ActionBase`
в `$defs` файла `common.schema.json`. Каждый Action ссылается на базу через
`allOf`, добавляет `type` с конкретным `const` и свой `details`. Неизвестные
поля полного объекта запрещены через `unevaluatedProperties: false`.
Схемы используют относительные ссылки, поэтому все файлы нужно хранить
в одном каталоге.

Генератор выносит встреченные nullable-скаляры в `$defs` файла
`common_types.schema.json`. Для именованных Go-типов используется их имя, например
`NullableAccountAddress` или `NullableHashType`. Для встроенных типов имя
строится по JSON-представлению. Например, `*int64` даёт `NullableInteger`,
а с тегом `json:",string"` — `NullableString`.
У `layerzero_send` и `layerzero_send_tokens` комиссии `native_fee` и `zro_fee`
имеют тип `*big.Int`. В JSON это целые числа произвольной точности или `null`,
поэтому для них тоже используется `NullableInteger`.

Поле с адресом выглядит так:

```json
"source": {
  "$ref": "common_types.schema.json#/$defs/NullableAccountAddress"
}
```

Определения используют уже выведенный JSON-тип. `OpcodeType` и
`NullableOpcodeType` принимают целые числа.
Сервер v1.3 сериализует `OpcodeType` в hex-строку. У контейнеров, полей
с ограничениями и остальных скаляров без `null` остаются свои схемы.

Основной вариант определяется через `RawAction{Type: name}`. Для `jetton_swap`
генератор дополнительно передаёт в `ParseRawAction` входы с `tonco` и
`dedust_v2`. Парсер определяет конкретную структуру `details`, а генератор
описывает оба варианта через `oneOf`. Для расширенного варианта поле
`min_out_amount` обязательно и допускает `null`.

`extra_currency_transfer` получается из `call_contract` и `ton_transfer`,
если в `RawAction` передать непустой `ExtraCurrencies`. Генератор берёт
имя и обе формы `details` из ответа парсера. Схема требует непустой объект
`extra_currencies` или `value_extra_currencies` в соответствующем варианте.
В схемах `call_contract` и `ton_transfer` карта может быть пустой или `null`.

## Сборка

```sh
make build
./bin/toncenter-action-type
```

Команда `make` без аргументов также собирает проект.

## Проверка

```sh
make check
```

Для отдельных проверок: `make test` и `make vet`.

### CI

```sh
make deps
make build
make test
make vet
make fmt-check
```

### Долгие проверки

```sh
make deps
make run
make test-live
make test-traces
```

### Проверка на реальных Actions

Сначала сгенерируйте схемы (`make run`), затем запустите:

```sh
make test-live
```

Команда читает `schemas/*.schema.json` и пропускает оба общих файла. Для частых
типов она запрашивает до 100 последних экшенов через `/api/v3/actions`.
Для редких типов команда запрашивает по одной странице из каждого известного
блока мастерчейна, передавая `mc_seqno`. Блоки Mainnet и Testnet перечислены
в `cmd/check-actions/live_blocks.go`. Каждый запрос передаёт
`action_type=<тип>` и `supported_action_types=<тип>`.
Типы, которые появляются только после разбора ответа, пропускаются в живом
режиме. Сохранённый ответ с `extra_currency_transfer` можно проверить офлайн.
Проверяется исходный JSON целого Action по JSON Schema Draft 2020-12, включая
неизвестные поля, `null`, вложенные объекты и обязательные поля. Числа
декодируются без потери точности.

Ответы сохраняются в `reports/actions/<тип>.json` или
`reports/actions/<тип>.<seqno>.json` для запросов по блоку. Для Testnet
имя файла имеет вид `<тип>.testnet.<seqno>.json`. Сводка, результаты по блокам
и ошибки записываются в `reports/actions/report.json`. Ошибка содержит индекс
экшена на странице, `action_id`, `trace_id`, `mc_seqno` для запроса по блоку
и описание с путём до проблемного значения.
Отчёт обновляется после каждого типа. Каталог `reports/` исключён из Git.

Статус `ok` означает, что все страницы содержат примеры и прошли проверку.
`invalid` указывает на несоответствие схеме, `empty` — на пустую страницу,
`error` — на ошибку API или чтения ответа. Типы с ошибками не останавливают
проверку остальных.
При любом результате кроме `ok` команда завершается с ненулевым кодом.
Редкий тип может вернуть меньше 100 примеров; это не ошибка.

По умолчанию между запросами выдерживается не менее 1,1 секунды.
Флаг `-attempts` задаёт число попыток на страницу, включая первый запрос.
По умолчанию это одна попытка с таймаутом 2 секунды (`-timeout`).
`make test-live` задаёт таймаут 8 секунд и до трёх попыток на страницу.
При большем числе попыток повторяются сетевые ошибки, HTTP 429 и 5xx
с учётом `Retry-After`. После исчерпания попыток проверка переходит к следующей
странице или типу.
Успешные запросы, пустые ответы и ошибки валидации не повторяются.
API-ключ необязателен и передаётся через переменную окружения `TONCENTER_API_KEY`.

Повторная проверка сохранённых ответов без сети использует те же блоки.

```sh
make test-saved
```

Её отчёт записывается отдельно в `reports/actions/report-offline.json`.
`extra_currency_transfer` включается в проверку, если сохранён его ответ.

Параметры можно изменить напрямую:

```sh
go run ./cmd/check-actions -limit 100 -schemas schemas -output reports/actions
go run ./cmd/check-actions -known-blocks -offline -output reports/actions
```

### Проверка по трассам из ton-indexer

После генерации схем запустите `make test-traces`. Команда берёт идентификаторы
трасс из `ton-index-worker/ton-mch-engine/goldens/fixtures.json`. На коммите
`04d0b1a` из 318 записей для проверки через API подходят 272. Команда
пропускает 44 синтетические трассы и два локальных запуска кошелька,
у которых поле `note` начинается с `synthetic:` или `Local W5R1 execution`.

Путь к локальному `ton-indexer` можно задать флагом `-indexer`. Если в старой
версии есть каталог `indexer/tests/test_cases/`, команда дополнительно
читает `trace-id` из YAML-файлов и объединяет кейсы с одинаковой трассой.

Команда запрашивает `/api/v3/actions` по каждой трассе, включая `accounts`
и `transactions_full`, и проходит все страницы по `next_cursor`. Если в
Mainnet Actions для трассы нет, команда повторяет запрос в Testnet. Для
пользовательского `-url` адрес Testnet можно задать через `-testnet-url`.
Для каждого Action выбирается схема по возвращённому `type` и проверяется
полный JSON. Кейсы служат источником идентификаторов трасс.

Все страницы трассы сохраняются массивом в
`reports/action-traces/responses/<trace-id>.json`. Страницы Testnet сохраняются
отдельно в `<trace-id>.testnet.json`. В `report.json` записываются кейсы каждой
трассы, ошибки и число прошедших Actions по типам. Если Actions для трассы нет
в обеих сетях, отчёт ставит статус `empty`. Этот статус, отсутствующие схемы
и ошибки дают ненулевой код выхода после проверки набора.
Для повторной проверки сохранённых ответов используйте `make test-traces-saved`.
Офлайн-отчёт записывается в `report-offline.json`.

Для прогона одной группы, например DeDust swaps, используйте одинаковый
`-group` при записи ответов и повторной проверке.

```sh
go run ./cmd/check-action-traces -group dedust-swaps
go run ./cmd/check-action-traces -group dedust-swaps -offline
```

Команда использует `TONCENTER_API_KEY`, если переменная задана. По умолчанию
между запросами проходит не менее 1,1 секунды. Полный прогон занимает несколько
минут.

Обычный `make check` работает без запросов к Toncenter.

`make fmt` форматирует код, а `make clean` удаляет собранный бинарный файл.

## Лицензия

Проект распространяется под лицензией [MIT](LICENSE).
