# Передача разработки 1–50 · 31 декабря 2026 года

Последняя контрольная точка с документацией — [fix/qa-ivory-recovery](https://github.com/Traliaa/l2solo-go/tree/fix/qa-ivory-recovery), [c465f09fa0fda2b5f6226555d377f7d278c57807](https://github.com/Traliaa/l2solo-go/commit/c465f09fa0fda2b5f6226555d377f7d278c57807). Все предыдущие ветки этого направления сохранены в её истории. В таблице приведены локальные имена этапов и ссылки на точные коммиты. Отдельные удалённые ссылки на каждый промежуточный этап не требуются для восстановления.

Незавершённая работа — [handoff/level50-20261231-wip](https://github.com/Traliaa/l2solo-go/tree/handoff/level50-20261231-wip), [7a9a612ffecd2c53078f7d2c0701b47402ffcb6c](https://github.com/Traliaa/l2solo-go/commit/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c). Эта опись добавлена отдельным коммитом поверх WIP. Не сливать автоматически.

Общая база с main — [34f309517cdc337507f88b5e3a759f06d6128558](https://github.com/Traliaa/l2solo-go/commit/34f309517cdc337507f88b5e3a759f06d6128558). При подготовке описи origin/main указывал на [24ac86f60f4e702a71edbe510b31e2fe3ce6cb26](https://github.com/Traliaa/l2solo-go/commit/24ac86f60f4e702a71edbe510b31e2fe3ce6cb26). Более позднюю работу коллеги в main в эти ветки не объединяли. Публикация в main и выкладка на 501 не выполнялись.

## Границы проверки

История охватывает остановки QA, обе профессии, отложенный зачёт, Artisan, навыки пяти маршрутов, торговцев, дроп 3053, свиток 736 и пешее возвращение из Ivory Tower. Результаты отдельных итераций и условия воспроизведения см. в [журнале](PROGRESS.md) и [матрице](FEATURE_PARITY.md). Проверки на выборках функций, XML и геоданных не подтверждают полное прохождение 1–50. Требуются проверка совместимости с новым main, полный CI, подтверждение транзакций и повторного входа. На этапе восстановления проверены 23 изолированных сценария. Временный стенд и локальные тайлы в Git не включены.

WIP ограничивает заказ по весу и числу мест. На пяти вторых классах изолированная проверка расчёта 1060 прошла для 24, 25, 245 и 250 свободных единиц веса, полной сумки и существующей стопки. В последнем прогоне 24 проверки с этим сценарием. Смешанные корзины с зарядами, реальная оплата и повтор при изменившихся ценах остаются непроверенными. Состояние игроков не изменялось.

## Этапы

| Локальная ветка | Вершина |
|---|---|
| `fix/level50-qa-stalls` | [96b5a306e813c8b6d7aacda629e85a1b402a0fa8](https://github.com/Traliaa/l2solo-go/commit/96b5a306e813c8b6d7aacda629e85a1b402a0fa8) |
| `fix/level50-orc-dwarf` | [ecb9aed2332b31a0d9d34a13ad02331e8dccc1ee](https://github.com/Traliaa/l2solo-go/commit/ecb9aed2332b31a0d9d34a13ad02331e8dccc1ee) |
| `fix/level50-first-professions` | [c49744a0f805a4a9c42a8b0a1575e75f3eb9165d](https://github.com/Traliaa/l2solo-go/commit/c49744a0f805a4a9c42a8b0a1575e75f3eb9165d) |
| `fix/level50-second-professions` | [009a9fdcb6c59c35d870ee3f7db2146c57585fed](https://github.com/Traliaa/l2solo-go/commit/009a9fdcb6c59c35d870ee3f7db2146c57585fed) |
| `fix/level50-trial-kill-delay` | [20fa4f6212a273f151bede16d2194b1e8fed9565](https://github.com/Traliaa/l2solo-go/commit/20fa4f6212a273f151bede16d2194b1e8fed9565) |
| `fix/level50-artisan-craft` | [100a650f336a4c5ba5a49ff32802623a4b2f7a78](https://github.com/Traliaa/l2solo-go/commit/100a650f336a4c5ba5a49ff32802623a4b2f7a78) |
| `fix/artisan-key-recovery` | [3fd32b316b00abb76b8c70f13a8cb4339ee4faa0](https://github.com/Traliaa/l2solo-go/commit/3fd32b316b00abb76b8c70f13a8cb4339ee4faa0) |
| `fix/artisan-ring-recovery` | [c43d420771f39eece82d8fc69700f2fb43163843](https://github.com/Traliaa/l2solo-go/commit/c43d420771f39eece82d8fc69700f2fb43163843) |
| `fix/qa-warsmith-hammer-crush` | [00170381e39769abc1ce09bc8abd907ec86b718f](https://github.com/Traliaa/l2solo-go/commit/00170381e39769abc1ce09bc8abd907ec86b718f) |
| `fix/qa-destroyer-strikes` | [c6557c4c8460ff5f40e451a6450407fe19216e6b](https://github.com/Traliaa/l2solo-go/commit/c6557c4c8460ff5f40e451a6450407fe19216e6b) |
| `fix/qa-knight-spellbooks` | [e93b9a06f9b2a4b244bfd82f1d6b45d1aac1ac48](https://github.com/Traliaa/l2solo-go/commit/e93b9a06f9b2a4b244bfd82f1d6b45d1aac1ac48) |
| `fix/qa-auras-drain` | [a0edd15b4df526923044420e0772a87808f3e119](https://github.com/Traliaa/l2solo-go/commit/a0edd15b4df526923044420e0772a87808f3e119) |
| `fix/qa-sting-progression` | [40507ec9d50ef64e3600444eeecb67f80f743826](https://github.com/Traliaa/l2solo-go/commit/40507ec9d50ef64e3600444eeecb67f80f743826) |
| `fix/qa-paladin-book` | [83c56b8c1b788c934a63cd9ec0c02aaee6feabc7](https://github.com/Traliaa/l2solo-go/commit/83c56b8c1b788c934a63cd9ec0c02aaee6feabc7) |
| `fix/qa-ivory-recovery` | [c465f09fa0fda2b5f6226555d377f7d278c57807](https://github.com/Traliaa/l2solo-go/commit/c465f09fa0fda2b5f6226555d377f7d278c57807) |

## Коммиты по порядку

В списке 68 коммитов сверх общей истории с main, включая объединения и WIP. Сохранены оригинальные заголовки Git.

- [aa88b44ade8391fc581fd007392479c9de5df03f](https://github.com/Traliaa/l2solo-go/commit/aa88b44ade8391fc581fd007392479c9de5df03f) Prefer directly reachable Bathis targets for the human QA pilot
- [78a130c1b8f88ae8e806f5d32c47031ca7d11c8b](https://github.com/Traliaa/l2solo-go/commit/78a130c1b8f88ae8e806f5d32c47031ca7d11c8b) Record level 50 QA findings and Bathis regression checks
- [e846a868c91ae5a0de95b2186ede27d4513ddec4](https://github.com/Traliaa/l2solo-go/commit/e846a868c91ae5a0de95b2186ede27d4513ddec4) Merge owner QA windows and CT0 reference materials into level50 branch
- [276812f806af515e9163c1e5b74233898c6742a3](https://github.com/Traliaa/l2solo-go/commit/276812f806af515e9163c1e5b74233898c6742a3) Reacquire a visible Bathis raider during an out-of-sight QA trip
- [f840fce80d033f7dfd612aa1a51b4657643e3c7a](https://github.com/Traliaa/l2solo-go/commit/f840fce80d033f7dfd612aa1a51b4657643e3c7a) Reconcile QA diagnosis with three windows from 501 and Java 0.1.27
- [56dfceb6b511913ecb61779e9e538532e893b469](https://github.com/Traliaa/l2solo-go/commit/56dfceb6b511913ecb61779e9e538532e893b469) Merge offline CT0 references and Bartz changes into level50 branch
- [d0ce327b305fc7d121c0a2684291241ca340b66d](https://github.com/Traliaa/l2solo-go/commit/d0ce327b305fc7d121c0a2684291241ca340b66d) Keep CT0 reference checksums stable on Windows checkouts
- [66bcc82bc6713887b475ea30c05a3daf1376d6fb](https://github.com/Traliaa/l2solo-go/commit/66bcc82bc6713887b475ea30c05a3daf1376d6fb) Reacquire eligible local targets on QA topaz and Bathis trips
- [96b5a306e813c8b6d7aacda629e85a1b402a0fa8](https://github.com/Traliaa/l2solo-go/commit/96b5a306e813c8b6d7aacda629e85a1b402a0fa8) Document offline verification and QA quest target regression
- [e2abfb32254e57766650d98314ee51d96a1f4f11](https://github.com/Traliaa/l2solo-go/commit/e2abfb32254e57766650d98314ee51d96a1f4f11) Rotate failed QA hunting fields and recover unproductive solo melee pursuits
- [041447fc3250aa63727e80dc1a80d6c37dd4f57e](https://github.com/Traliaa/l2solo-go/commit/041447fc3250aa63727e80dc1a80d6c37dd4f57e) Merge current Bartz main into early QA recovery branch
- [ecb9aed2332b31a0d9d34a13ad02331e8dccc1ee](https://github.com/Traliaa/l2solo-go/commit/ecb9aed2332b31a0d9d34a13ad02331e8dccc1ee) Document early QA recovery, CT0 checks and remaining evidence gaps
- [e977f26ac6707ed82340e5eb7f286b8cb7c94cb0](https://github.com/Traliaa/l2solo-go/commit/e977f26ac6707ed82340e5eb7f286b8cb7c94cb0) Merge starter services and warehouse changes from origin/main into first professions
- [fa86ce39a6261966fd8cefaa4abd79641af7d52b](https://github.com/Traliaa/l2solo-go/commit/fa86ce39a6261966fd8cefaa4abd79641af7d52b) Delay CT0 knight quest credits and complete five QA first-transfer routes and lessons
- [c49744a0f805a4a9c42a8b0a1575e75f3eb9165d](https://github.com/Traliaa/l2solo-go/commit/c49744a0f805a4a9c42a8b0a1575e75f3eb9165d) Document CT0 first profession checks and remaining integration gaps
- [6701b78483860b0a6e197dd51bf3a9a59670146b](https://github.com/Traliaa/l2solo-go/commit/6701b78483860b0a6e197dd51bf3a9a59670146b) Fix QA trial equipment, Warsmith progress and second profession lessons and dialogs
- [b092b35a423f9a14eead9dab78c14aa12a50c9e0](https://github.com/Traliaa/l2solo-go/commit/b092b35a423f9a14eead9dab78c14aa12a50c9e0) Record CT0 levels 20–40 trial checks and integration gaps
- [009a9fdcb6c59c35d870ee3f7db2146c57585fed](https://github.com/Traliaa/l2solo-go/commit/009a9fdcb6c59c35d870ee3f7db2146c57585fed) Merge current raid and clan updates into second professions branch
- [1bde6947bec61cf0e7fa3de033bdf2ed587c3724](https://github.com/Traliaa/l2solo-go/commit/1bde6947bec61cf0e7fa3de033bdf2ed587c3724) Delay CT0 second-profession kill credit and guard death, replay and quest transitions
- [20fa4f6212a273f151bede16d2194b1e8fed9565](https://github.com/Traliaa/l2solo-go/commit/20fa4f6212a273f151bede16d2194b1e8fed9565) Document CT0 delayed kill regression, checks and limits for five routes
- [46a09b4befe86219e2ceb59b49c7a344972bb892](https://github.com/Traliaa/l2solo-go/commit/46a09b4befe86219e2ceb59b49c7a344972bb892) Validate CT0 Artisan crafting and preserve surplus at the Titan key hand-in
- [100a650f336a4c5ba5a49ff32802623a4b2f7a78](https://github.com/Traliaa/l2solo-go/commit/100a650f336a4c5ba5a49ff32802623a4b2f7a78) Record Artisan resource ledger, CT0 checks and QA recovery limits
- [3f35eba3fd5d7f76c312941b3344f2a4b6f5d3e5](https://github.com/Traliaa/l2solo-go/commit/3f35eba3fd5d7f76c312941b3344f2a4b6f5d3e5) Recover interrupted Artisan Titan Key orders with one verified fresh Ring of Devotion
- [a89db354ab957072cf78616e96095ec8715c99a2](https://github.com/Traliaa/l2solo-go/commit/a89db354ab957072cf78616e96095ec8715c99a2) Merge main b3d48eb and retain both development logs
- [3fd32b316b00abb76b8c70f13a8cb4339ee4faa0](https://github.com/Traliaa/l2solo-go/commit/3fd32b316b00abb76b8c70f13a8cb4339ee4faa0) Document CT0 Titan Key recovery economics and isolated replay checks
- [0d858cd8597ec5b8fbab29266f2ae75b814d0142](https://github.com/Traliaa/l2solo-go/commit/0d858cd8597ec5b8fbab29266f2ae75b814d0142) Recover partial Guildsman ring orders with priced CT0 drops and preserved crystal balances
- [c43d420771f39eece82d8fc69700f2fb43163843](https://github.com/Traliaa/l2solo-go/commit/c43d420771f39eece82d8fc69700f2fb43163843) Record partial ring recovery checks and Warsmith level 40-50 priority
- [63e42eed04ec002b4335b2983d723934cdbcea38](https://github.com/Traliaa/l2solo-go/commit/63e42eed04ec002b4335b2983d723934cdbcea38) Teach QA Warsmith Hammer Crush and prioritize eligible casts in both combat modes
- [00170381e39769abc1ce09bc8abd907ec86b718f](https://github.com/Traliaa/l2solo-go/commit/00170381e39769abc1ce09bc8abd907ec86b718f) Record CT0 Hammer Crush rank checks, isolation limits and five-route review
- [60de382779ce51e750b6d7e06a7c856cdcad048e](https://github.com/Traliaa/l2solo-go/commit/60de382779ce51e750b6d7e06a7c856cdcad048e) Merge main 02f34f1 and preserve coalition and QA logs
- [98972209ec75fb70626e1179d187c3daf1e64cd9](https://github.com/Traliaa/l2solo-go/commit/98972209ec75fb70626e1179d187c3daf1e64cd9) Select Destroyer strikes with independent reuse and continue knight Shield Mastery
- [c6557c4c8460ff5f40e451a6450407fe19216e6b](https://github.com/Traliaa/l2solo-go/commit/c6557c4c8460ff5f40e451a6450407fe19216e6b) Document Destroyer and shield checks and the missing spellbook route
- [c36003c313e2c08a5b05da1a43c307247fca71df](https://github.com/Traliaa/l2solo-go/commit/c36003c313e2c08a5b05da1a43c307247fca71df) Buy CT0 knight spellbooks through QA shop visits and bind intermediate ranks
- [e93b9a06f9b2a4b244bfd82f1d6b45d1aac1ac48](https://github.com/Traliaa/l2solo-go/commit/e93b9a06f9b2a4b244bfd82f1d6b45d1aac1ac48) Record CT0 spellbook routes, isolated checks and remaining gaps
- [a63d8fcd179317ec1e08760d611cbac42249f5b1](https://github.com/Traliaa/l2solo-go/commit/a63d8fcd179317ec1e08760d611cbac42249f5b1) Train both elven auras from CT0 shops and resolve Drain Health against the captured monster
- [d989275b3c3573cd13e185439aa5f90d08f13bd1](https://github.com/Traliaa/l2solo-go/commit/d989275b3c3573cd13e185439aa5f90d08f13bd1) Upgrade weaker elven auras and test competition for spellbook funds
- [0523b00039b1551cd6b8435f66edc0eb3348d644](https://github.com/Traliaa/l2solo-go/commit/0523b00039b1551cd6b8435f66edc0eb3348d644) Bind Human Knight Shield Stun, respect SHOCK resistance and select it with a shield
- [241fd24996dc1fd1836f5ddab06ddd5fbceff6e2](https://github.com/Traliaa/l2solo-go/commit/241fd24996dc1fd1836f5ddab06ddd5fbceff6e2) Merge main 5fad263 and preserve both QA and logistics records
- [a0edd15b4df526923044420e0772a87808f3e119](https://github.com/Traliaa/l2solo-go/commit/a0edd15b4df526923044420e0772a87808f3e119) Document aura, Drain Health and Shield Stun coverage and test boundaries
- [5dc088aeee855c7986cb7642004e4663a70c0af8](https://github.com/Traliaa/l2solo-go/commit/5dc088aeee855c7986cb7642004e4663a70c0af8) Select Sting on both dark knight paths and preserve fractional bleed ticks across refreshes
- [93fa51370762a3ad4f779d09ff8f7756e20ad04f](https://github.com/Traliaa/l2solo-go/commit/93fa51370762a3ad4f779d09ff8f7756e20ad04f) Apply CT0 NPC bleed resistance and the attack element to Sting
- [57cc904c43ff6e5133a02bd4b45046477f98e3b8](https://github.com/Traliaa/l2solo-go/commit/57cc904c43ff6e5133a02bd4b45046477f98e3b8) Keep QA knights shield-compatible and preserve equipped Sting weapons
- [15104744b3cfcad06117b4d6f2a01ea94d8875db](https://github.com/Traliaa/l2solo-go/commit/15104744b3cfcad06117b4d6f2a01ea94d8875db) Train knight Focus Mind in sequence and apply CT0 MP regeneration order
- [8b76e28226cf60588d7036707e672dc570eba70c](https://github.com/Traliaa/l2solo-go/commit/8b76e28226cf60588d7036707e672dc570eba70c) Keep the Holy Blessing recipient across selection changes
- [73e30fcd900c2ad606f6a85b34bff00d79d1a1f1](https://github.com/Traliaa/l2solo-go/commit/73e30fcd900c2ad606f6a85b34bff00d79d1a1f1) Train Deflect Arrow on three knight paths and prepare it against bow users
- [2bfcfe3722c3daa0e5ddf5c0771c7c5f1e10be0b](https://github.com/Traliaa/l2solo-go/commit/2bfcfe3722c3daa0e5ddf5c0771c7c5f1e10be0b) Recover knight shield and Sting setups from already owned weapons
- [15c98556d33e85bbb511bfdfbb21ea25a22f6073](https://github.com/Traliaa/l2solo-go/commit/15c98556d33e85bbb511bfdfbb21ea25a22f6073) Bind Divine Heal ranks and let QA knights buy book 1378, train and self-heal
- [1d6fb542686dfe267e36a39c2401f3df879f7703](https://github.com/Traliaa/l2solo-go/commit/1d6fb542686dfe267e36a39c2401f3df879f7703) Train Holy Blessing from a looted book and restore the QA combat target
- [0dfdcd75c266965d3acf9cf6eb57971388a37d94](https://github.com/Traliaa/l2solo-go/commit/0dfdcd75c266965d3acf9cf6eb57971388a37d94) Merge origin/main 837a8fd and retain both development journals
- [a74cbe40ccd767cf123857ed558c076b5bc350ac](https://github.com/Traliaa/l2solo-go/commit/a74cbe40ccd767cf123857ed558c076b5bc350ac) Exercise the Action packet when switching targets during Sting
- [40507ec9d50ef64e3600444eeecb67f80f743826](https://github.com/Traliaa/l2solo-go/commit/40507ec9d50ef64e3600444eeecb67f80f743826) Record knight skill coverage, reproductions and outstanding CT0 checks
- [6eff6dd13c8aa4dbf327708cdede55e8a76aaf77](https://github.com/Traliaa/l2solo-go/commit/6eff6dd13c8aa4dbf327708cdede55e8a76aaf77) Pin ordinary CT0 Holy Blessing drop, rate and level gap boundaries
- [9dedc7de1da86571e3c2ef5b77a90677a5d07419](https://github.com/Traliaa/l2solo-go/commit/9dedc7de1da86571e3c2ef5b77a90677a5d07419) Plan bounded solo Paladin pulls from the real Enchanted Stone Golem drop index
- [9dcd0777439340e393dd533eec6a67b9decd3728](https://github.com/Traliaa/l2solo-go/commit/9dcd0777439340e393dd533eec6a67b9decd3728) Recover owned Holy Blessing drops through ordinary ground pickup after auto-loot fallback
- [3a2822767e9d75008d4598424b6558e14c60fa67](https://github.com/Traliaa/l2solo-go/commit/3a2822767e9d75008d4598424b6558e14c60fa67) Resolve ordinary Scroll of Escape 736 through CT0 skill 2013 and mapped town spawns
- [bfb9daaf0ab255230a066d3a5ad1ec6615f1d1d3](https://github.com/Traliaa/l2solo-go/commit/bfb9daaf0ab255230a066d3a5ad1ec6615f1d1d3) Buy a single escape scroll and validate the Ivory Tower south bridge before hunting
- [058187b95c45facc31c84ed33248704755182718](https://github.com/Traliaa/l2solo-go/commit/058187b95c45facc31c84ed33248704755182718) Decode CT0 map region coordinates for town recall and restart
- [bb7f076a8f614b493a01b0446331ceb6de0f2a65](https://github.com/Traliaa/l2solo-go/commit/bb7f076a8f614b493a01b0446331ceb6de0f2a65) Recall solo QA Paladin to Oren for an affordable Holy Blessing lesson
- [4616f28386f27125f4b31cdd87e1fc48561b0b3e](https://github.com/Traliaa/l2solo-go/commit/4616f28386f27125f4b31cdd87e1fc48561b0b3e) Merge commit 'b4c91d6' into fix/qa-paladin-book
- [06ba2f5508a5eadcc6412883795a28c1e6170ece](https://github.com/Traliaa/l2solo-go/commit/06ba2f5508a5eadcc6412883795a28c1e6170ece) Protect QA travel reserve and reject substitute Oren destinations during Holy Blessing hunt
- [500adc00ca79ecff108b21b20f838e3f41196d39](https://github.com/Traliaa/l2solo-go/commit/500adc00ca79ecff108b21b20f838e3f41196d39) Check Oren return points against CT0 teacher menus, class lists and terrain
- [1cd64af9699e888133e69b26ca8b57f33f7c0ca0](https://github.com/Traliaa/l2solo-go/commit/1cd64af9699e888133e69b26ca8b57f33f7c0ca0) Merge commit '34f3095' into fix/qa-paladin-book
- [83c56b8c1b788c934a63cd9ec0c02aaee6feabc7](https://github.com/Traliaa/l2solo-go/commit/83c56b8c1b788c934a63cd9ec0c02aaee6feabc7) Record Paladin book route, CT0 comparisons and isolated test boundaries
- [bedc792754cfe5d0d2998992a30d3ae890334e80](https://github.com/Traliaa/l2solo-go/commit/bedc792754cfe5d0d2998992a30d3ae890334e80) Walk the verified eastern Ivory Tower ramp to Oren after a lost final scroll cast
- [bf9023c84f2fc25ecd291dd0e4dc7e063608f6fe](https://github.com/Traliaa/l2solo-go/commit/bf9023c84f2fc25ecd291dd0e4dc7e063608f6fe) Preflight the remaining Ivory route and verify accepted MoveToLocation steps after reconnect
- [265e65ae5ede6161cf76f31289d7b7d8b1847fe2](https://github.com/Traliaa/l2solo-go/commit/265e65ae5ede6161cf76f31289d7b7d8b1847fe2) Avoid replaying Escape from restored scroll stacks and wait out immobilization
- [c465f09fa0fda2b5f6226555d377f7d278c57807](https://github.com/Traliaa/l2solo-go/commit/c465f09fa0fda2b5f6226555d377f7d278c57807) Document Ivory recovery, interrupted cast semantics and terrain coverage
- [7a9a612ffecd2c53078f7d2c0701b47402ffcb6c](https://github.com/Traliaa/l2solo-go/commit/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c) WIP: fit QA supply orders to available inventory space, mixed orders pending verification

## Код (62)

- [internal/interlude/career_events.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/career_events.go)
- [internal/interlude/career_second.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/career_second.go)
- [internal/interlude/career_second_physical.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/career_second_physical.go)
- [internal/interlude/career_spawns.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/career_spawns.go)
- [internal/interlude/career_store.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/career_store.go)
- [internal/interlude/combat.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/combat.go)
- [internal/interlude/dark_fighters.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/dark_fighters.go)
- [internal/interlude/duty_spirits.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/duty_spirits.go)
- [internal/interlude/dwarf_pack.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/dwarf_pack.go)
- [internal/interlude/dwarf_session.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/dwarf_session.go)
- [internal/interlude/dwarf_trials.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/dwarf_trials.go)
- [internal/interlude/escape_scroll.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/escape_scroll.go)
- [internal/interlude/fighter.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/fighter.go)
- [internal/interlude/fighter_paths.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/fighter_paths.go)
- [internal/interlude/game.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/game.go)
- [internal/interlude/home_scroll.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/home_scroll.go)
- [internal/interlude/inventory.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/inventory.go)
- [internal/interlude/life.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/life.go)
- [internal/interlude/monster.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/monster.go)
- [internal/interlude/npc.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/npc.go)
- [internal/interlude/profession/promotion.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/profession/promotion.go)
- [internal/interlude/profession_control.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/profession_control.go)
- [internal/interlude/profession_elements.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/profession_elements.go)
- [internal/interlude/profession_hate.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/profession_hate.go)
- [internal/interlude/profession_pole.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/profession_pole.go)
- [internal/interlude/profession_training.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/profession_training.go)
- [internal/interlude/qa_policy.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/qa_policy.go)
- [internal/interlude/qa_route.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/qa_route.go)
- [internal/interlude/qa_stall.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/qa_stall.go)
- [internal/interlude/qa_trial_items.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/qa_trial_items.go)
- [internal/interlude/quest402_events.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/quest402_events.go)
- [internal/interlude/restart.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/restart.go)
- [internal/interlude/skills.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/skills.go)
- [internal/interlude/starter_debuff.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/starter_debuff.go)
- [internal/interlude/starter_recipes.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/starter_recipes.go)
- [internal/interlude/starter_skills.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/starter_skills.go)
- [internal/interlude/trainer.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/trainer.go)
- [internal/interlude/trial_kill.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/trial_kill.go)
- [internal/interlude/world_bartz_combat.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_bartz_combat.go)
- [internal/interlude/world_course.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_course.go)
- [internal/interlude/world_course_route.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_course_route.go)
- [internal/interlude/world_gear.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_gear.go)
- [internal/interlude/world_hunt_level.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_hunt_level.go)
- [internal/interlude/world_party_skills.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_party_skills.go)
- [internal/interlude/world_qa.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa.go)
- [internal/interlude/world_qa_arrow.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_arrow.go)
- [internal/interlude/world_qa_book.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_book.go)
- [internal/interlude/world_qa_cart.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_cart.go)
- [internal/interlude/world_qa_crystal.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_crystal.go)
- [internal/interlude/world_qa_equipment.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_equipment.go)
- [internal/interlude/world_qa_escape_shop.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_escape_shop.go)
- [internal/interlude/world_qa_holy.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_holy.go)
- [internal/interlude/world_qa_hunt.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_hunt.go)
- [internal/interlude/world_qa_ivory.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_ivory.go)
- [internal/interlude/world_qa_ivory_walk.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_ivory_walk.go)
- [internal/interlude/world_qa_lesson.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_lesson.go)
- [internal/interlude/world_qa_travel.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_travel.go)
- [internal/interlude/world_second.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_second.go)
- [internal/interlude/world_smith.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_smith.go)
- [internal/interlude/world_supply.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_supply.go)
- [internal/interlude/world_town.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_town.go)
- [internal/interlude/world_trio_hunt.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_trio_hunt.go)

## Тесты (49)

- [internal/interlude/career_second_physical_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/career_second_physical_test.go)
- [internal/interlude/career_world_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/career_world_test.go)
- [internal/interlude/dark_fighters_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/dark_fighters_test.go)
- [internal/interlude/drain_health_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/drain_health_test.go)
- [internal/interlude/dwarf_world_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/dwarf_world_test.go)
- [internal/interlude/escape_scroll_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/escape_scroll_test.go)
- [internal/interlude/fighter_paths_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/fighter_paths_test.go)
- [internal/interlude/holy_blessing_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/holy_blessing_test.go)
- [internal/interlude/profession/qa_routes_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/profession/qa_routes_test.go)
- [internal/interlude/profession/revisit_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/profession/revisit_test.go)
- [internal/interlude/qa_policy_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/qa_policy_test.go)
- [internal/interlude/qa_stall_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/qa_stall_test.go)
- [internal/interlude/restart_map_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/restart_map_test.go)
- [internal/interlude/starter_skills_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/starter_skills_test.go)
- [internal/interlude/trial_kill_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/trial_kill_test.go)
- [internal/interlude/warsmith_trials_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/warsmith_trials_test.go)
- [internal/interlude/world_qa_arrow_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_arrow_test.go)
- [internal/interlude/world_qa_bathis_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_bathis_test.go)
- [internal/interlude/world_qa_book_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_book_test.go)
- [internal/interlude/world_qa_cart_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_cart_test.go)
- [internal/interlude/world_qa_crystal_route_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_crystal_route_test.go)
- [internal/interlude/world_qa_crystal_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_crystal_test.go)
- [internal/interlude/world_qa_destroyer_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_destroyer_test.go)
- [internal/interlude/world_qa_divine_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_divine_test.go)
- [internal/interlude/world_qa_early_hunt_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_early_hunt_test.go)
- [internal/interlude/world_qa_escape_shop_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_escape_shop_test.go)
- [internal/interlude/world_qa_finish_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_finish_test.go)
- [internal/interlude/world_qa_first_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_first_test.go)
- [internal/interlude/world_qa_focus_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_focus_test.go)
- [internal/interlude/world_qa_hammer_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_hammer_test.go)
- [internal/interlude/world_qa_holy_drop_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_holy_drop_test.go)
- [internal/interlude/world_qa_holy_gate_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_holy_gate_test.go)
- [internal/interlude/world_qa_holy_oren_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_holy_oren_test.go)
- [internal/interlude/world_qa_holy_recall_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_holy_recall_test.go)
- [internal/interlude/world_qa_holy_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_holy_test.go)
- [internal/interlude/world_qa_ivory_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_ivory_test.go)
- [internal/interlude/world_qa_ivory_walk_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_ivory_walk_test.go)
- [internal/interlude/world_qa_key_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_key_test.go)
- [internal/interlude/world_qa_knight_gear_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_knight_gear_test.go)
- [internal/interlude/world_qa_lesson_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_lesson_test.go)
- [internal/interlude/world_qa_paladin_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_paladin_test.go)
- [internal/interlude/world_qa_ring_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_ring_test.go)
- [internal/interlude/world_qa_shield_stun_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_shield_stun_test.go)
- [internal/interlude/world_qa_shield_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_shield_test.go)
- [internal/interlude/world_qa_sting_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_sting_test.go)
- [internal/interlude/world_qa_topaz_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_topaz_test.go)
- [internal/interlude/world_qa_trial_weapon_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_qa_trial_weapon_test.go)
- [internal/interlude/world_racial_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_racial_test.go)
- [internal/interlude/world_smith_test.go](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/internal/interlude/world_smith_test.go)

## Документация и настройки (3)

- [docs/.gitattributes](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/docs/.gitattributes)
- [docs/FEATURE_PARITY.md](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/docs/FEATURE_PARITY.md)
- [docs/PROGRESS.md](https://github.com/Traliaa/l2solo-go/blob/7a9a612ffecd2c53078f7d2c0701b47402ffcb6c/docs/PROGRESS.md)

## Продолжение после WIP · 31 декабря, срез 1478c97

Рабочая ветка [fix/qa-mixed-supplies](https://github.com/Traliaa/l2solo-go/tree/fix/qa-mixed-supplies). В её истории достижимы все 15 прежних рабочих веток из этой описи и передача `e79de77`. Старый WIP `7a9a612` сохранён в истории. Открытая тогда проверка корзины закрыта в `c225709`, `c350f2f`, `0bfc398`, `550c087`. Повторно накладывать отдельные коммиты и WIP не нужно. Сравнение с `16f8dbf` на срезе кода дало 87 собственных коммитов без слияний, 146 файлов Go, включая 68 файлов тестов. Полная опись воспроизводится командами ниже.

```sh
git log --no-merges --format="%H %s" 16f8dbf..1478c97
git diff --name-status 16f8dbf...1478c97
git merge-base --is-ancestor e79de77 1478c97
```

| Результат после первой описи | Опорные SHA |
|---|---|
| Смешанные закупки пяти маршрутов, место, фактическое списание, повтор и резерв | c225709, c350f2f, 0bfc398, 7e87e76 |
| Изготовление зарядов и пополнение руды, восстановление книги и изучение рангов | 3b5d678, 6e471eb, 462e15b, ff2d0c2, 8872a2d, ab19624 |
| Группы дропа ×1 и распределение по сохранённому предмету | f2ddf41, e982b53 |
| Обучение Crystallize, свитки, C-кристаллы и защита прежних вещей | 28f210d, 841ab68, 7b2e1ff |
| Башня Крумы, Мозелла, Понти и Excuro | eb7d063, a9c9c9d |
| Платный выезд из Диона, возврат, Lakin, Оникс и парные слоты | e168e4c, 7920c96, 56d7048, 7c8cd6d, 1478c97 |

[Аудит требований](LEVEL50_AUDIT_20261231.md) и [журнал проверок](PROGRESS.md) фиксируют границы результатов. Объединение с main, проверка общего CI и решение о развёртывании остаются за единым координатором. Владелец запретил запускать дополнительные миры. Ветка не содержит рабочего кластера, игровых данных или локальных секретов.
