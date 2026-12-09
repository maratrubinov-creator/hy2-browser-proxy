# Hy2 Browser Proxy

Расширение для Firefox, которое пускает через Hysteria2 (и VLESS) **только трафик браузера**.
Системный трафик не затрагивается. Протокол реализует локальное ядро
[sing-box](https://github.com/SagerNet/sing-box), расширение управляет им через native messaging.

```
Firefox ── proxy.onRequest ──▶ SOCKS5 127.0.0.1:<случайный порт, логин/пароль>
   ▲                                   │
   │ native messaging (stdio)          ▼
extension ◀──────────▶ hy2host ──запускает──▶ sing-box ══ Hysteria2 / VLESS ══▶ сервер
```

Почему так: расширения не умеют ни UDP/QUIC, ни слушать локальный порт, поэтому
протокол внутри браузера не реализовать. Подробности — в истории обсуждения.

## Состав

- `extension/` — WebExtension (Firefox, MV2). Профили, парсер ссылок, правила, popup и страница настроек.
- `host/` — native host на Go: запускает и останавливает sing-box, генерирует его конфиг.
- `scripts/install-host.sh` — регистрация host для Firefox (Linux/macOS).

## Запуск (Linux/macOS)

1. Нужен бинарник `sing-box` (положите рядом с host, в `PATH` или укажите `HY2_CORE=/путь/sing-box`).
2. Сборка и регистрация host:
   ```sh
   cd host && go build -o hy2host . && cd ..
   scripts/install-host.sh "$PWD/host/hy2host"
   ```
3. Firefox → `about:debugging#/runtime/this-firefox` → «Загрузить временное дополнение» →
   `extension/manifest.json`.
4. В popup вставьте ссылку `hysteria2://…` или `vless://…`, нажмите «Подключить».

ID расширения (`hy2-browser@example.org`) — заглушка; он прописан в `manifest.json`
и в `allowed_extensions` host. Для публикации замените в обоих местах
(`install-host.sh` принимает ID вторым аргументом).

## Windows: установка для теста

Сборка пакета (на любой ОС с Go и `zip`):

```sh
scripts/build-windows.sh          # или: scripts/build-windows.sh arm64
```

Получится `dist/hy2-browser-windows.zip`: `hy2host.exe`, неподписанный `hy2-browser.xpi`,
`install.ps1`/`install.cmd`, `uninstall.ps1`/`uninstall.cmd`.

На Windows: распаковать, запустить `install.cmd` (права администратора не нужны).
Установщик:

1. копирует файлы в `%LOCALAPPDATA%\Hy2BrowserProxy`;
2. скачивает `sing-box.exe` с GitHub (последний релиз) — или берёт локальный архив:
   `install.cmd -SingBoxZip C:\путь\sing-box-…-windows-amd64.zip` (SHA-256 печатается; можно
   сверить через `-SingBoxSha256`; версию можно зафиксировать `-SingBoxVersion 1.12.0`);
3. пишет манифест host и регистрирует его в `HKCU\Software\Mozilla\NativeMessagingHosts\hy2host`.

Затем добавьте расширение в Firefox:

- быстрый тест (любой Firefox, до перезапуска): `about:debugging#/runtime/this-firefox` →
  «Загрузить временное дополнение» → `%LOCALAPPDATA%\Hy2BrowserProxy\hy2-browser.xpi`;
- постоянно: Firefox Developer Edition / Nightly / ESR с `xpinstall.signatures.required = false`
  либо подписать расширение как «unlisted» на addons.mozilla.org. Обычный Firefox неподписанные
  дополнения не принимает.

Если что-то не работает — смотрите `%LOCALAPPDATA%\Hy2BrowserProxy\hy2host.log` (там же вывод
sing-box). Подробнее логи ядра: переменная окружения `HY2_CORE_LOG=info` (или `debug`) перед запуском Firefox.

Удаление: «Параметры → Приложения → Hy2 Browser Proxy → Удалить» либо
`%LOCALAPPDATA%\Hy2BrowserProxy\uninstall.cmd`; затем удалить дополнение в `about:addons`.
Деинсталлятор останавливает процессы, убирает записи реестра (host и «Приложения») и каталог установки.

Особенности Windows-версии host: окно консоли у ядра скрыто; host и ядро помещены в Job Object
с kill-on-close, так что при падении host ядро не остаётся висеть.

## Тесты

```sh
cd host && go test ./...        # конфиг sing-box, фрейминг, жизненный цикл ядра (на поддельном ядре)
cd extension && node --test     # парсер ссылок и правила маршрутизации
```

## Что есть и чего нет

Есть:
- hysteria2 (пароль, salamander-обфускация, SNI, insecure), vless (tcp/ws; tls/reality; flow).
- Режимы «весь трафик браузера» и «по правилам» (`proxy|direct домен`, первое совпадение).
- Локальные адреса всегда идут напрямую.
- Защита от утечек: DNS через прокси (`proxyDNS`), fail-closed, если прокси включён, а ядро не работает.
- Локальный порт защищён случайным логином/паролем, конфиг ядра лежит во временном каталоге с правами 0600.
- Ядро завершается вместе с браузером; на Linux — и при аварийном падении host (Pdeathsig).

Нет / TODO:
- Chrome (MV3, PAC, там нет SOCKS5-авторизации → нужен HTTP-inbound с `onAuthRequired`).
- Несколько профилей одновременно, привязка к контейнерам Firefox.
- Port hopping (диапазоны портов), grpc/xhttp-транспорты, AmneziaWG.
- Windows: сделан PowerShell-инсталлятор (см. выше), но не проверен на реальной машине. Нет .exe/MSI-установщика, подписи кода, Chrome. macOS/Linux: только `install-host.sh`.
- Политика WebRTC (утечка IP), тест связи с сервером («проверить профиль»).

## Не проверено (нужна проверка вручную)

- Структура конфига sing-box проверена только тестами на своё же представление, но **не** самим
  `sing-box check`: в среде разработки не было бинарника. Первым делом запустите
  `sing-box check -c` на сгенерированном конфиге с вашей версией ядра.
- Поведение Firefox при недоступном прокси: fail-closed построен на SOCKS-адресе `127.0.0.1:1`.
  Убедитесь вручную, что запросы падают, а не уходят напрямую (учтите настройку `network.proxy.failover_direct`).
- Windows-пакет собран кросс-компиляцией, а PowerShell-скрипты я не смог запустить (нет `pwsh`): они проверены только чтением. Первый запуск — главный тест. Неподписанный `hy2host.exe` может вызвать предупреждение SmartScreen или антивируса.
- Сам Firefox-код (`background.js`, popup, options) проверен только на синтаксис, в браузере не запускался.
