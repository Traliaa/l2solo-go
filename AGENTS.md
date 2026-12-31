# L2Solo Go

Перед работой проверьте `git status -sb`, `git log -3 --oneline` и базу задачи. Ищите внутри выбранного worktree через `git grep` по исходникам, для новых файлов используйте `rg` в конкретном пакете. Не обходите соседние копии, архивы и патчи без необходимости.

Читайте подходящие разделы docs/SPEC.md, docs/ROADMAP.md, docs/PROGRESS.md и docs/FEATURE_PARITY.md. Найдите строки командой `rg -ni 'термин|имя теста' docs/{SPEC,ROADMAP,PROGRESS,FEATURE_PARITY}.md | cut -c1-160`, затем прочитайте разделы целиком, включая общие ограничения. Расширяйте поиск для сквозных изменений и при недостатке контекста. Сверяйте записи с текущим кодом. Повторно читайте изменившиеся части через git diff.

## Карта internal/interlude

| Область | Вход в код | Пример проверки |
|---|---|---|
| Сессия и бой | game.go ListenGame, monster.go landResolved | TestAnimationLiveCombat |
| Обучение и эффекты | career_second.go, trainer.go, skills.go | TestCareerWorld/training/second |
| Квесты | story.go storyAction, docs/QUEST_INVENTORY.tsv | TestLivingWorldsStory |
| Кланы и замки | clans_live.go clanMenu, gludio_owner.go | TestDestinyLiveCastle |
| Предметы и торговля | inventory.go readItem, player_trade.go nearTrader | TestMarketPostgres |
| Группа и добыча | party_rewards.go partyShares | TestPartyProtocol |
| Боты | world_bazaar.go, world_hunt_formation_test.go | TestHuntPullReadiness |

Проверяйте `//go:build` и условия `t.Skip` конкретного теста. Например, TestBotHuntRecovery требует `-tags localdev,botworldtest`. Отмечайте пропущенные сценарии отдельно. В ходе работы запускайте целевые тесты с `-count=1`. Полные логи сохраняйте вне репозитория, проверяйте код возврата и приводите только итоги и относящиеся к сбою строки. Перед сдачей перечитайте весь итоговый diff и проверьте все затронутые сценарии.

Генерируйте storage через sqlc generate. Сначала собирайте web, затем запускайте make check. Для интеграции используйте только отдельный временный кластер. Не меняйте upstream и действующие серверы. Обновляйте матрицу возможностей и журнал проверок.

В конце каждой итерации обновляйте список веток GitHub и проверяйте изменения коллеги. Сверяйте, какие коммиты уже вошли в main. Объединяйте завершённые и согласованные изменения в main после проверки общего результата. Сохраняйте незакоммиченные правки и историю, не применяйте force push. При запрете выкладки оставляйте изменения в отдельной ветке. Публикация в main запускает автодеплой на 501. Сверяйте отдельно SHA в GitHub, результат CI и установленную версию.
