# Происхождение
[LICENSE оригинала](https://github.com/pmbstyle/L2Solo/blob/a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e/LICENSE) и README указывают Apache 2.0. При распространении производного кода учитывать [раздел 4](https://www.apache.org/licenses/LICENSE-2.0), включая копию лицензии, отметки изменений, сохранение применимых уведомлений и NOTICE при наличии. Права на клиент, карты, тексты, бренды и прочие сторонние ресурсы отдельно не установлены. На момент первоначального аудита код и данные upstream не включались. Перед релизом собрать лицензии зависимостей Go и npm.

В internal/interlude использованы форматы и обработчики из предоставленного архива Living Worlds 485ebb43 с уведомлениями L2jMobius. Текст уведомления находится в internal/interlude/NOTICE. Перечень файлов приведён в PROTOCOL_C6.md. Java-дерево, движок Blowfish из архива, клиент и игровые данные в репозиторий не добавлены.

Для перенесённых компонентов GeoEngine и pathfinding см. internal/interlude/NOTICE. Отдельный пакет internal/livingpop переносит правила Living Worlds 485ebb43 под GPL-3.0-or-later, текст лицензии находится в internal/livingpop/COPYING. Пакет пока не импортируется игровым сервером. Перед распространением объединённой сборки необходимо проверить условия лицензирования.

Каталог internal/botconfig/catalog.json адаптирован из config/default.ini и launcher/main/{config,settings-layout,settings-help}.cjs проекта pmbstyle/L2Solo a09aef1. Сохранены исходные справочные тексты, изменены структура, параметры подключения и лимиты. internal/botconfig/gateway.go адаптирует OpenRouterGateway.js к Go. Текст Apache 2.0 в internal/botconfig/LICENSE. Эти компоненты добавлены после первоначального аудита.

Для переноса физических атак и квестов Q00001 и Q00002 использованы отдельные файлы версии Living Worlds 485ebb43 с уведомлением Copyright (c) 2013 L2jMobius. Уведомление и условия MIT сохранены в [internal/interlude/NOTICE](../internal/interlude/NOTICE). Проверенные файлы включают Creature.java, Formulas.java, PhysicalDamage.java, Attackable.java, QuestState.java, QuestList.java, RequestQuestAbort.java, Inventory.java, BodyPart.java, GameTimeTaskManager.java, Q00001_LettersOfLove.java и Q00002_WhatWomenWant.java.

Это указание относится к названным файлам. В корне Living Worlds находится GPLv3. В Heal.java указана GPL-3.0-or-later. Новые изменения лечения из локального этапа 60fc697 исключены. Исходные Java, XML, HTML-диалоги и геоданные для этого этапа не распространяются. Скрипты читают предоставленные пользователем файлы локально.

internal/bots/party.go адаптирует PartyLLMRouter.js проекта pmbstyle/L2Solo a09aef1 на Go для первого сообщения группы. См. [Apache 2.0](../internal/botconfig/LICENSE) и [описание изменений](BOT_PARTY.md).

internal/bots/population/lifecycle.go адаптирует одиночные переходы PopulationService.js, PopulationConfig.js, HotActivation.js и Cooldown.js из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Изменения и границы переноса](BOT_POPULATION.md).

internal/bots/population/seed.go и intake.go адаптируют PopulationSeedPlanner, GeneratedColdSeeder, PopulationIntakePolicy и BotPersonaTypes из pmbstyle/L2Solo a09aef1. seed_tables.go содержит преобразованные таблицы из этих модулей и ClassProgression. Скрипт testdata/seed.cjs воспроизводит таблицы и тестовые примеры. [Apache 2.0](../internal/botconfig/LICENSE).

internal/bots/population/hunt*.go адаптируют RestPolicy, BotRoles, HuntingState, RestingState, BotTargetScorer, BotHuntingTargetPolicy, LevelingRoutes, SpotService, BotHuntingGroundPolicy, GearGradeRule и BotDecisionService из pmbstyle/L2Solo a09aef1. testdata/hunt.cjs извлекает правила одиночных маршрутов и тегов для hunt_tables.go. [Apache 2.0](../internal/botconfig/LICENSE). [Объём переноса](BOT_HUNTING.md).

internal/bots/population/suppl*.go адаптируют части HealingPotionStock, RestPotion, ColdRest, ShotStock, C4BeginnerShots, ConsumableTarget, KitRule, EconomicValuation, PurchaseFunding, TownShotLoad, NpcRestockPlan, BotTownTravel, TripPayment, HuntingState и ShoppingState из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Границы переноса](BOT_SUPPLIES.md).

internal/bots/population/economy*.go и изменения supply_visit.go адаптируют части ItemDisposition, BotMarketPricing, BotEconomyPricing, NpcSellRules, MarketListingPolicy, MarketPricing, PriceDecision, EconomicValuation, TendencyRoll, SellJunk, WishNetwork, BotWeaponCompatibility и GearAcquisitionPlanner из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Эталонные данные и границы переноса](BOT_ECONOMY.md).

internal/bots/population/acquisition.go адаптирует выбор обычных маршрутов GearAcquisitionPlanner и оценку доступных денег PurchaseFunding из pmbstyle/L2Solo a09aef1. testdata/acquisition.cjs строит примеры из локальной копии. [Apache 2.0](../internal/botconfig/LICENSE). [Описание](BOT_ECONOMY.md).

internal/bots/population/equipment*.go и изменения цикла охоты и снабжения адаптируют части GearAcquisitionPlanner, PartyHuntingTarget, ColdCraftingService, CraftProfitPolicy, BotEquipmentUpgrade, BotEquipmentCompatibility и BotWeaponCompatibility из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Описание и генератор эталонов](BOT_EQUIPMENT.md).

### Параметры PA_UP и PA_DOWN

Загрузчик и синтетические примеры написаны на Go для локального пакета Living Worlds 0.1.27. Два файла из data/stats/skills сверены побайтно с предоставленным архивом. Параметры abnormalLevel, abnormalTime, abnormalType и isDebuff сверены с model/skill/Skill.java из 485ebb43 (уведомление L2jMobius в internal/interlude/NOTICE). У Buff.java заголовок GPL-3.0-or-later. Исходники обработчиков и таблицы игрового пакета в это изменение не включены.

internal/bots/population/trade*.go и изменения расчёта экономики адаптируют части PriceBelief, PriceDecision, TendencyRoll, OfferQuery, OfferOrder, ColdMarketService, ReadyTradeChoice и MarketPricing из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Описание и генератор эталонов](BOT_TRADE.md).

### Боевые эффекты 1068 и 1164

Основание для расчёта шанса и приоритета повторных эффектов в modifier_combat.go — Formulas.java, EffectList.java, Skill.java и PlayerConfig.java из предоставленного архива Living Worlds 485ebb43. Эти файлы содержат уведомление L2jMobius, сохранённое в internal/interlude/NOTICE. Использованы существующие Go-обработчики сервера и параметры загружаемого пакета. Исходные Java-обработчики и XML в поставку не входят.

internal/bots/population/market*.go, negotiation.go и изменения торговых решений адаптируют части KnowledgeLearning, TendencyRoll, MarketCounters, PriceLearning, PriceBelief, BoardLook, MarketPricing, BuyAdPolicy, BidPurchaseAlternative и BotNegotiationService из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Описание и генератор эталонов](BOT_MARKET.md).

internal/bots/population/social*.go и связь с торгом адаптируют части InteractionMemoryPolicy, CombatHelpPolicy, OpponentAidPolicy, RelationshipLayers, BotSocialMemory, PlayerPartyRelationship и BotFriendship из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Источники и проверка](BOT_SOCIAL.md).

internal/bots/population/party*.go адаптируют части PopulationService, BackgroundPartyComposition, BackgroundPartyAffinity, PersonaPartyPolicy, TendencyRoll, PartyMemoryPreference, PartyHuntingAssembly, PartyHuntingTarget, BackgroundPartyResolver, PartyRewardMath, SharedHuntMemory, SharedHuntActivity и BotFriendship из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Источники и проверка](BOT_GROUPS.md).

internal/bots/population/party_combat*.go, party_buff*.go, party_loot.go и изменения набора группы адаптируют части PartyClassTactics, BotSkillIntent, PartyHealPolicy, RaidHealQueue, BotRoles, BotClassPolicy, PartyBuffLoadout, BackgroundResolver, RestPolicy, ColdPartyRevival, Formulas, PartyAgreement, PartyLootAllocator, CraftMaterialParty и PartyStay из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Источники, таблицы и проверки](BOT_GROUP_COMBAT.md).

internal/bots/population/clan*.go адаптируют части ClanSimulationPolicy, ClanSimulationService, ClanSimulationConfig, ClanRules, ClanNameCatalog, ClanRosterDemand, ClanContributionPolicy, ClanWarehousePolicy, ClanWarehouseService, ClanStrategyPolicy, ClanGoalPolicy, ClanGoalService, ClanEconomyService, ClanLevelSpRepository, ClanHall/Runtime, ClanHall/Repository и Database из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Источники и проверки](BOT_CLANS.md).

internal/bots/population/clan_social.go, clan_war.go, clan_contest.go и части clan_diplomacy.go адаптируют ClanSocialPolicy, ClanWarRules, ClanWarPolicy, ClanWarView, ClanWarConfig, ClanWarDirector, ClanPartyHelp, SpotContest, VisibleStrength, PvpAggression и ResourceCompetitionPolicy из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Происхождение и границы расширения](BOT_DIPLOMACY.md).

internal/bots/population/siege*.go адаптируют BotSiege, BotSiegeReadiness, BotAttackPlan, BotDefense, Rules, CastleFinance и Repository из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Источники и границы](BOT_SIEGE.md).

internal/bots/population/siege_assault.go, siege_route.go и siege_battle.go адаптируют части BotAssault, BotAttackPlan, BotSiegeMovement, Rules и CastleSiege из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Источники и границы](BOT_ASSAULT.md).

internal/siegepreview/castle.go адаптирует правила преград и маршрут основного входа Gludio из Barriers и BotSiegeProfiles в pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Границы и проверка](BOT_SIEGE_WORLD.md). Внешняя геодата и определения замка не распространяются.

internal/siegepreview/combat.go, guards.go, targets.go адаптируют части BotSiegeTargets, BotAssault, BotDefense, Runtime, CastleSiege и PartyCombatState из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Источники и границы](BOT_SIEGE_FIELD.md).

internal/siegepreview/skills.go и spell_*.go адаптируют правила классов, эффектов и управления MP из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Источники и границы](BOT_SIEGE_MAGIC.md). Данные active.json не распространяются.

internal/siegepreview/training.go, rotation.go, shots.go и расчёт заряженных эффектов адаптируют части ClassProgression, Skillset, BotCombatUtility, ShotStock, Formulas и HitRules из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Источники и границы](BOT_SIEGE_ROTATION.md). Внешние таблицы умений и оружия не распространяются.

internal/siegepreview/mastery.go, physical.go и passives.json адаптируют части CalculateStats, Attack, AttackRange, C4SkillRules, Formulas и HitRules из pmbstyle/L2Solo a09aef1. Таблица параметров 25 пассивных умений и контрольные примеры созданы testdata/physical.cjs. [Apache 2.0](../internal/botconfig/LICENSE). [Источники и границы](BOT_SIEGE_PHYSICAL.md).

internal/siegepreview/position.go, combo.go, swing.go и связанные изменения адаптируют части BotPvpPositioning, BotRetreatPlanner, BotCombatUtility, ChargeLifecycle, C4SkillRules, C4SkillEffects, Attack и Formulas из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Источники и границы](BOT_SIEGE_TACTICS.md).

internal/siegepreview/defense.go, survival.go и связанные изменения адаптируют части HitRules, Formulas, C4SkillRules, C4SkillEffects, BotPvpDefense, BotPvpRisk, PvpAggression и BotRetreatPlanner из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Источники и границы](BOT_SIEGE_DEFENSE.md).

internal/siegepreview/companion*.go и связанные изменения адаптируют части SummonerTactics, ColdSummonProfile, PetHealRule, PetTankRule, ReceivedHit, C4SkillRules, SummonControl, PetRules, PetRuntime, PetInventory и BabyPetAI из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Источники и границы](BOT_SIEGE_COMPANIONS.md).

internal/siegepreview/necromancy.go, cubic.go, servitor.go и связанные изменения адаптируют части SummonerTactics, NpcSkills, CubicControl, C4SkillRules, C4SkillEffects, Attack и Formulas из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Источники и границы](BOT_SIEGE_NECROMANCY.md).

internal/siegepreview/pet_progress.go, pet_ride.go, wyvern.go и связанные изменения адаптируют части PetRules, PetRuntime, PetInventory, PetMount, PetQuest, Q421_LittleWingsBigAdventure, NpcDied и CastleServices из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Источники и границы](BOT_PET_LIFECYCLE.md).

### World Observer Interlude

Из предоставленного L2Solo (pmbstyle/L2Solo a09aef1, Apache-2.0) взяты web/world-icons.svg и начальные стили application.css для web/world.css. Изменены интеграция Svelte, сетки, адаптивность, темы и навигация. [Текст лицензии](../internal/botconfig/LICENSE). Логотип, карты, изображения предметов и данные игры загружаются из частных архивов оператора вне Git и не входят в лицензию кода.

internal/siegepreview/pet_quest.go, pet_shop.go, flight.go и связанные изменения адаптируют части PetTicketQuest, Q042–044, Q419–421, PetExchangeData, NpcShopBuyLists, PlayerMoveDestination и PetMount из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Источники и границы](BOT_PET_JOURNEYS.md).

internal/siegepreview/travel.go, travel.json, materials.go, air_combat.go и testdata/travel.* адаптируют правила и таблицы TravelRoutes, TownRespawn, C4GatekeeperTeleports, C4LateTownGatekeepers, NpcShopBuyLists, ItemAcquisitionCatalog, ProgressionRates и Actor/Attack из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Описание изменений](BOT_TRAVEL_AIR.md).

internal/siegepreview/regions.go адаптирует часть правил DataCache, Knowledge/SpawnCatalog, World/World и World/WorldConstants из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Границы переноса](BOT_REGIONS.md). Координаты спавнов и геоданные читаются из частного пакета оператора.

internal/siegepreview/wildlife.go, wild_ai.go и изменения регионального симулятора адаптируют правила DataCache, SpawnNpcs, RaidBossMinionManager, NpcAggro, NpcAggroRange, NpcWander и SocialAggro из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Источники и отличия](BOT_WILDLIFE.md).

internal/siegepreview/raid_*.go и связанные изменения адаптируют правила RaidBossBalance, RaidCurse, RespawnPolicy, GrandBossRules, GrandBossRuntime, RaidBossMinionManager, OpportunisticRaidPolicy, RaidCasualtyPolicy и RaidMinionPriority из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Описание изменений](BOT_RAIDS.md). Данные шаблонов и геометрия остаются в частном пакете.

internal/siegepreview/raid_rules.json, testdata/raid.cjs и код подготовки, боя и наград рейда адаптируют C4SkillRules, RaidCombatAssessment, RaidSupplyPolicy, RaidSupplyPreparation, ShotStock, ProgressionRates и PartyLootAllocator из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Изменения и способ пересборки](BOT_RAID_RESOURCES.md).

internal/siegepreview/raid_channel.go и связанный код адаптируют ClanRaidExpedition, ClanRaidPolicy, RaidCasualtyPolicy, RaidEncounterScope и BotRaidSafety из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Особенности переноса и расширения симулятора](BOT_RAID_CHANNEL.md).

internal/siegepreview/raid_front.go и связанные изменения адаптируют параметры и правила ClanWarConfig, BotClanWarOperation, BotPvpThreats и BotPvpTactics из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Особенности применения в симуляторе](BOT_EPIC_PVP.md).

internal/siegepreview/raid_calendar.go и связанные изменения адаптируют правила GrandBossRaidLifecycle, ClanRaidFailurePolicy, ClanEquipmentService и PopulationConfig из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Изменения в симуляторе](BOT_EPIC_CALENDAR.md).

internal/siegepreview/raid_finance.go, raid_warehouse.go и связанные изменения адаптируют ClanRaidSupply, RaidSupplyPolicy, ClanWarehousePolicy, ClanWarehouseEquipmentPolicy, ClanEquipmentPolicy, GearGradeRule и BotEquipmentUpgrade из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Описание переноса](BOT_EPIC_FINANCE.md).

internal/siegepreview/epic_effects.go и связанные изменения адаптируют параметры C4EquipmentItemSkills и формулы HitRules, Actor/Attack и C4SkillEffects из pmbstyle/L2Solo a09aef1. [Apache 2.0](../internal/botconfig/LICENSE). [Описание изменений и отличий симулятора](BOT_EPIC_EFFECTS.md).

Для [четырёх дополнительных эпических рейдов](BOT_HIGH_EPICS.md) сверены числовые параметры и правила доступа с [Lisvus fdc7e33](https://gitlab.com/TheDnR/l2j-lisvus/-/tree/fdc7e33af5d69067b41a6ee7cc7c07fe7aa35975), закреплённым в генераторе L2Solo. Реализация Go написана для симулятора. Дамп SQL, сценарии Java, XML, ресурсы клиента и геоданные в репозиторий не добавлялись.

Для [квестов доступа](BOT_EPIC_ACCESS.md) сверены этапы, шансы и параметры целей из заданий 337, 348 и 618 [Lisvus fdc7e33](https://gitlab.com/TheDnR/l2j-lisvus/-/tree/fdc7e33af5d69067b41a6ee7cc7c07fe7aa35975/datapack/data/scripts/quests). Код Go написан отдельно. Генератор testdata/travel.cjs извлекает также цены предметов 1831 и 1061 из NpcShopBuyLists закреплённой версии L2Solo.

Для [навигации рейдов](BOT_EPIC_NAVIGATION.md) сверены правила GeodataEngine и C4GatekeeperTeleports из L2Solo a09aef1, точки появления и переходы ToIVortex и GrandBossTeleporters из Lisvus fdc7e33. Поиск пути реализован в Go поверх существующего чтения CT0. Файлы геодаты в репозиторий не добавлены.

## Справочные файлы CT0 0.1.27

Исключение из первоначального состава — [материалы №402](qa-402/README.md) из предоставленного патча. Сохранены [лицензия архива](qa-402/LICENSE) и исходное уведомление Java. Материалы не подключены к сборке сервера.

## Справочный комплект 0.1.27

[Разделы с исходниками](ct0-0.1.27/README.md) собраны из предоставленного L2-Living-Worlds-0.1.27-patch.zip. Сохранены исходные байты, уведомления и [лицензия из корня патча](ct0-0.1.27/LICENSE). К серверной сборке материалы не подключены.
