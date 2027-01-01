"""Extract CT0 character, skill, item, NPC and spawn XML plus server terrain to a new directory."""
import argparse
import json
from pathlib import Path
import re
import shutil
import tempfile
from zipfile import ZipFile

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("archive", type=Path)
parser.add_argument("destination", type=Path)
args = parser.parse_args()
target = args.destination.absolute()
if target.exists() or target.is_symlink():
    parser.error("destination must be new")
allowed = re.compile(
    r"(?:[\w .-]+/)*dist/game/(data/(?:"
    r"scripts/quests/Q00003_WillTheSealBeBroken/[0-9]{5}-[0-9]{2}\.html?|"
    r"scripts/quests/Q00008_AnAdventureBegins/[0-9]{5}-[0-9]{2}\.html?|"
    r"scripts/quests/Q00103_SpiritOfCraftsman/[0-9]{5}-[0-9]{2}\.html?|"
    r"scripts/quests/Q00106_ForgottenTruth/[0-9]{5}-[0-9]{2}\.html?|"
    r"scripts/quests/Q00165_ShilensHunt/[0-9]{5}-[0-9]{2}\.html?|"
    r"scripts/quests/Q00166_MassOfDarkness/[0-9]{5}-[0-9]{2}\.html?|"
    r"scripts/quests/Q00167_DwarvenKinship/[0-9]{5}-[0-9]{2}\.html?|"
    r"scripts/quests/Q00168_DeliverSupplies/[0-9]{5}-[0-9]{2}\.html?|"
    r"scripts/quests/Q00169_OffspringOfNightmares/[0-9]{5}-[0-9]{2}\.html?|"
    r"scripts/quests/Q00170_DangerousSeduction/[0-9]{5}-[0-9]{2}\.html?|"
    r"html/(?:noquest|alreadycompleted)\.htm|scripts/quests/(?:Q00001_LettersOfLove|Q00002_WhatWomenWant)/\d{5}-\d{2}\.htm|"
    r"scripts/quests/Q00004_LongLiveThePaagrioLord/(?:30578-0[0-6]|(?:30559|30560|30562|30566|30585|30587)-0[12])\.htm|"
    r"scripts/quests/Q00005_MinersFavor/(?:30554-0[1-6]|30526-0[1-3]|(?:30517|30518|30520)-0[12])\.htm|"
    r"scripts/quests/Q00006_StepIntoTheFuture/(?:30006-0[1-6]|30033-0[1-4]|30311-0[123]|30311-03a)\.htm|"
    r"scripts/quests/Q00007_ATripBegins/(?:30146-0[1-6]|30146-01a|30148-0[1-3]|30154-0[1-3])\.htm|"
    r"scripts/quests/Q00009_IntoTheCityOfHumans/(?:30583-0[01]a?|30571-0[01]|30571-01a|30576-0[01])\.htm|"
    r"scripts/quests/Q00010_IntoTheWorld/(?:30533-0[1-5]|30533-01a|30520-0[1-4]|30520-0[24]a|30650-0[1-4])\.htm|"
    r"scripts/quests/Q00011_SecretMeetingWithKetraOrcs/(?:31296-0[1-4]|31256-0[1-3]|31371-0[12])\.htm|"
    r"scripts/quests/Q00012_SecretMeetingWithVarkaSilenos/(?:31296-0[1-4]|31258-0[1-3]|31378-0[12])\.htm|"
    r"scripts/quests/Q00013_ParcelDelivery/(?:31274-[0-2]|31539-[01])\.htm|"
    r"scripts/quests/Q00014_WhereaboutsOfTheArchaeologist/(?:31263-[0-2]|31538-[01])\.htm|"
    r"scripts/quests/Q00015_SweetWhispers/(?:31302-0[01]a?|31518-0[01]|31518-01a|31517-0[01])\.htm|"
    r"scripts/quests/Q00016_TheComingDarkness/(?:31517-[0-4]|31517-[03]a|3151[2-6]-[0-2]|altar_nocrystal)\.htm|"
    r"scripts/quests/Q00017_LightAndDarkness/(?:31517-0[1-7]|315(?:0[89]|1[01])-0[1-4])\.htm|"
    r"scripts/quests/Q00018_MeetingWithTheGoldenRam/(?:31314-0[1-4]|31315-0[1-3]|31555-0[12])\.htm|"
    r"scripts/quests/Q00019_GoToThePastureland/(?:31302-0[0-3]|31537-0[0-2])\.htm|"
    r"scripts/quests/Q00020_BringUpWithLove/31537-(?:0[1-9]|1[0-2])\.htm|"
    r"scripts/quests/Q00021_HiddenTruth/(?:31328-0[1-6]|313(?:48|49|50)-01|31522-0[1-5]|31523-0[1-4]|31524-0(?:[1-7]|7a)|31525-0[12]|31526-(?:0[0-9]|1[0-5]))\.htm|"
    r"scripts/quests/Q00022_TragedyInVonHellmannForest/(?:31328-(?:0[1-9]|01b|09a|1[0-9]|2[0-3])|31334-(?:0[1-9]|1[0-8])|31527-0[1-5]|31528-0[1-8]|31529-(?:0[1-9]|03a|1[0-9]|13a))\.htm|"
    r"scripts/quests/Q00023_LidiasHeart/(?:31328-(?:00a?|0[1-35-9]|1[0-9]|2[01])|31386-0[1-4]|3152[34]-0[1-6]|31526-(?:0[0-9]|1[0-3])|31530-0[1-3])\.htm|"
    r"scripts/quests/Q00024_InhabitantsOfTheForestOfTheDead/(?:31(?:389|522)-(?:0[1-9]|1[0-9]|2[0-2])|31389-16a|31531-0[1-3]|31532-(?:0[1-9]|07a|1[0-9]|20))\.htm|"
    r"scripts/quests/Q00025_HidingBehindTheTruth/(?:31348-(?:0[1-9]|1[0-8])|31349-(?:0[0-9]|10)|31522-(?:0[1-9]|1[0-6])|31531-0[1-3]|31532-(?:0[1-9]|1[0-9]|2[01])|3153[34]-0[12]|31535-0[1-6]|31536-01)\.htm|"
    r"scripts/quests/Q00027_ChestCaughtWithABaitOfWind/(?:31570-0[1-9]|31434-0[1-3])\.htm|"
    r"scripts/quests/Q00028_ChestCaughtWithABaitOfIcyAir/(?:31572-0[1-9]|31442-0[1-3])\.htm|"
    r"scripts/quests/Q00050_LanoscosSpecialBait/31570-0[1-7]\.htm|"
    r"scripts/quests/Q00051_OFullesSpecialBait/31572-0[1-7]\.htm|"
    r"scripts/quests/Q00029_ChestCaughtWithABaitOfEarth/(?:31574-0[1-9]|30909-0[1-3])\.htm|"
    r"scripts/quests/Q00030_ChestCaughtWithABaitOfFire/(?:31577-0[1-9]|30629-0[1-3])\.htm|"
    r"scripts/quests/Q00052_WilliesSpecialBait/31574-0[1-7]\.htm|"
    r"scripts/quests/Q00053_LinnaeusSpecialBait/31577-0[1-7]\.htm|"
    r"scripts/quests/Q00031_SecretBuriedInTheSwamp/(?:31555-0[0-7]|31555-00a|3166[1-5]-0[0-2]|31663-00a)\.htm|"
    r"scripts/quests/Q00032_AnObviousLie/(?:30094-(?:[0-9]|1[0-4])|30120-(?:[0-2]|0a)|31706-[0-5])\.htm|"
    r"scripts/quests/Q00033_MakeAPairOfDressShoes/(?:30164-[012]|30164-1a|30838-[0-7]|30838-0[ab]|30838-[45]a|31520-(?:0|1a?))\.htm|"
    r"scripts/quests/Q00034_InSearchOfCloth/(?:30088-(?:[0-5]|0[ab]|[134]a)|30165-(?:[0-3]|[13]a)|30294-(?:0|1a?))\.htm|"
    r"scripts/quests/Q00037_MakeFormalWear/(?:30842-(?:[0-2]|0a)|31520-(?:[0-7]|[135]a)|31521-(?:[0-3]|[13]a)|31627-[0-2])\.htm|"
    r"scripts/quests/Q00035_FindGlitteringJewelry/(?:30091-(?:[0-5]|0[ab]|[14]a)|30879-(?:0|1a?))\.htm|"
    r"scripts/quests/Q00036_MakeASewingKit/30847-(?:[0-5]|0[ab]|[14]a)\.htm|"
    r"scripts/quests/Q00038_DragonFangs/(?:30034-(?:0[1-6]|02[ab]|0[456]a)|30344-(?:0[1-3]|02a)|30386-(?:0[1-4]|0[1-3]a))\.htm|"
    r"scripts/quests/Q00039_RedEyedInvaders/(?:30332-(?:[0-5]|[23]a)|30334-[0-3])\.htm|"
    r"scripts/quests/Q00042_HelpTheUncle/(?:30828-0(?:[0-7]|[0135]a)|30735-0(?:5|6a?))\.htm|"
    r"scripts/quests/Q00043_HelpTheSister/(?:30829-0(?:[0-7]|[0135]a)|30097-0(?:5|6a?))\.htm|html/petmanager/30828\.htm|"
    r"scripts/quests/Q00044_HelpTheSon/(?:30827-0(?:[0-7]|[0135]a)|30505-0(?:5|6a?))\.htm|html/petmanager/30827\.htm|"
    r"scripts/quests/(?:Q00045_ToTalkingIsland|Q00046_OnceMoreInTheArmsOfTheMotherTree|Q00047_IntoTheDarkElvenForest|Q00048_ToTheImmortalPlateau|Q00049_TheRoadHome)/"
    r"(?:30097-(?:0[1-9]|01a|1[0-2])|(?:30090|30094|30116)-0[1-3])\.htm|"
    r"scripts/quests/Q00101_SwordOfSolidarity/(?:30008-0(?:[1-6]|[135]a|2[ab])|30283-0(?:[1-6]|4a))\.htm|"
    r"scripts/quests/Q00102_SeaOfSporesFever/(?:30284-0[02-9]|30156-0[3-7]|(?:30217|30219|30221|30285)-01)\.htm|"
    r"scripts/quests/Q00105_SkirmishWithOrcs/30218-0[0-8]\.htm|"
    r"scripts/quests/Q00107_MercilessPunishment/(?:30568-(?:0[0-9]|10)|30580-01)\.htm|"
    r"scripts/quests/Q00108_JumbleTumbleDiamondFuss/(?:30516-0[12]|3052[19]-0[1-3]|30522-0[1-4]|30523-0[0-8]|30526-0[1-8]|30555-0[1-5])\.htm|"
    r"scripts/quests/Q00109_InSearchOfTheNest/[0-9]{5}-[0-9]{2,3}[a-c]?\.htm|"
    r"scripts/quests/Q00110_ToThePrimevalIsle/[0-9]{5}-[0-9]{2,3}[a-c]?\.htm|"
    r"scripts/quests/Q00115_TheOtherSideOfTruth/(?:32018|32020|32022|Sculpture)-[0-9]{2}a?\.htm|scripts/ai/areas/FrozenLabyrinth/Rafforty/32020\.html|"
    r"scripts/quests/Q00116_BeyondTheHillsOfWinter/(?:30535|32052)-[0-9]{2}\.htm|"
    r"scripts/quests/Q00117_TheOceanOfDistantStars/(?:3205[2-5]|32076)-[0-9]{2}\.htm|"
    r"scripts/village_master/ClanMaster/9000-12a?\.htm|"
    r"scripts/quests/Q00503_PursuitOfClanAmbition/(?:30512|30645|3075[89]|3076[0-6]|30868)-[0-9]{2}[a-z]?\.htm|"
    r"scripts/quests/Q00501_ProofOfClanAlliance/3075[6-9]-[0-9]{2}[ab]?\.htm|"
    r"scripts/quests/Q00118_ToLeadAndBeLed/30298-[0-9]{2}[a-g]?\.html?|"
    r"scripts/quests/Q00111_ElrokianHuntersProof/[0-9]{5}-[0-9]{2,3}[a-c]?\.htm|"
    r"scripts/quests/Q00112_WalkOfFate/(?:30572-0[0-3]|32017-0[12])\.htm|"
    r"scripts/quests/Q00113_StatusOfTheBeaconTower/(?:31979-0[0-3]|32016-0[12])\.htm|"
    r"scripts/quests/Q00619_RelicsOfTheOldEmpire/31538-(?:0[1-46-9]|10)\.htm|"
    r"scripts/quests/Q00620_FourGoblets/(?:3192[1-4]-01|31452-0[1-5])\.htm|"
    r"zones/effect\.xml|Doors\.xml|scripts/ai/areas/ImperialTomb/FourSepulchers/(?:3192[5-9]|3193[0-9]|3194[0-4]|31452|Gatekeeper-no)\.html|"
    r"scripts/ai/areas/ImperialTomb/FourSepulchers/FourSepulchers\.xml|"
    r"scripts/ai/areas/ImperialTomb/FourSepulchers/3192[1-4](?:-(?:FULL|NE|NL|NS|OK|SE|SP))?\.html|"
    r"scripts/quests/Q00620_FourGoblets/31453-[0-9]{2}a?\.htm|zones/custom_script\.xml|"
    r"scripts/quests/Q00119_LastImperialPrince/(?:31453|32009)-[0-9]{2}[ab]?\.htm|"
    r"scripts/ai/areas/ImperialTomb/FourSepulchers/31453\.html|"
    r"scripts/quests/Q00120_PavelsLastResearch/3204[1-7]-[0-9]{2}[abc]?\.htm|"
    r"scripts/quests/Q00121_PavelTheGiant/(?:31961|32041)-[12]a?\.htm|"
    r"scripts/quests/Q00114_ResurrectionOfAnOldManager/(?:32041|32046|32047|32050|31961)-[0-9]{2}[ab]?\.htm|"
    r"scripts/quests/Q00104_SpiritOfMirrors/(?:30017-0[0-5]|3004[135]-01)\.htm|"
    r"html/fisherman/3157[0247]\.htm|"
    r"scripts/ai/areas/BeastFarm/Tunatun/31537\.html|"
    r"multisell/30689300[123]\.xml|"
    r"scripts/custom/ShadowWeapons/exchange_(?:no|d|c|both)\.html|"
    r"scripts/ai/others/Abercrombie/31555-0[179]\.html|"
    r"Routes\.xml|SkillLearn\.xml|MerchantPriceConfig\.xml|zones/(?:custom_town|water|custom_water)\.xml|buylists/\d+\.xml|teleporters/town/\d+\.xml|html/teleporter/teleports\.htm|html/trainer/\d+-noteach\.htm|"
    r"scripts/quests/(?:Q00999_T0Tutorial/\d{5}-\d{2}a?|Q00255_Tutorial/tutorial_(?:09|11|15))\.htm|"
    r"scripts/quests/Q00401_PathOfTheWarrior/(?:30010-(?:0[1-9]|1[0-3]|02b)|30253-(?:0[1-5]|03b))\.htm|"
    r"scripts/quests/Q00403_PathOfTheRogue/(?:30379-(?:0[1-9]|1[01]|02a)|30425-0[1-8])\.htm|"
    r"scripts/quests/Q00406_PathOfTheElvenKnight/(?:30327-(?:0[1-9]|1[01]|02a)|30317-0[1-6])\.htm|"
    r"scripts/quests/Q00407_PathOfTheElvenScout/(?:30328-(?:0[1-8]|02a)|30334-01|30337-0[1-9]|30426-0[124])\.htm|"
    r"scripts/quests/Q00416_PathOfTheOrcShaman/(?:30585-(?:0[1-9]|02a|1[0-3]|11[abc])|30502-0[1-7]|30592-0[1-5]|30593-0[1-6]|31979-0[1-3]|32057-0[1-5]|32090-(?:0[1-6]|01[ab]))\.htm|"
    r"scripts/quests/(?:Q00262_TradeWithTheIvoryTower/30137|Q00264_KeenClaws/30136)-0[1-5]\.htm|"
    r"scripts/quests/(?:Q00263_OrcSubjugation/30346|Q00265_BondsOfSlavery/30357)-0[0-7]\.htm|"
    r"scripts/quests/(?:Q00319_ScentOfDeath/30138|Q00324_SweetestVenom/30351)-0[2-6]\.htm|"
    r"scripts/quests/Q00320_BonesTellTheFuture/30359-0[02-6]\.htm|"
    r"scripts/quests/(?:Q00431_WeddingMarch/31042|Q00432_BirthdayPartySong/31043)-0[0-6]\.htm|"
    r"scripts/quests/(?:Q00601_WatchingEyes/31683-0[1-7]|Q00602_ShadowOfLight/31683-0(?:[1-6]|2a))\.htm|"
    r"scripts/quests/Q00426_QuestForFishingShot/(?:01|0[3-9]|[1-3][0-9]|4[0-8])\.htm|"
    r"html/common/crafting_01\.htm|scripts/quests/Q00422_RepentYourSins/(?:30981-(?:0[1-9]|1[0-9]|20)|(?:30668|30597|30612|30718)-0[1-4]|30300-0[1-3])\.htm|scripts/ai/others/BlackJudge/30981\.html|"
    r"scripts/quests/Q00421_LittleWingsBigAdventure/(?:30610-0[1-7]|30747-(?:0[1-9]|1[0-8]))\.htm|"
    r"scripts/quests/Q00420_LittleWing/(?:30608-0[1-6]|30610-(?:0[1-9]|1[0-4])|30711-(?:0[1-9]|10)|30747-(?:0[1-9]|1[0-5]|14t)|(?:30748|30749|30752)-0[1-5]|(?:30750|30751)-0[1-6]|30829-0[1-4])\.htm|html/petmanager/30829\.htm|"
    r"scripts/quests/Q00419_GetAPet/(?:(?:30072|30091)-0[12]|30256-0[1-3]|30731-(?:0[1-9]|1[0-6]|2[0-9]|3[0-3]))\.htm|html/petmanager/30731\.htm|"
    r"scripts/quests/Q00418_PathOfTheArtisan/(?:30298-0[1-7]|30317-(?:0[1-9]|1[0-2])|30527-(?:0[1-9]|02a|08[ab]|09a)|30531-0[1-5]|31956-0[1-4]|31963-(?:0[1-9]|06a|10)|32052-(?:0[1-9]|02a|06a|1[01]))\.htm|"
    r"scripts/village_master/AllianceMaster/9001-0[1-4]\.htm|"
    r"scripts/village_master/DwarfWarehouseChange2/30511-(?:0[1-9]|1[0-2])\.htm|"
    r"scripts/ai/areas/(?:KetraOrcOutpust/KetraOrcSupport/(?:31371-(?:no|friend)|31372-0[134])|VarkaSilenosBarracks/VarkaSilenosSupport/(?:31378-(?:no|friend)|31379-0[134]))\.html|"
    r"scripts/quests/(?:Q00605_AllianceWithKetraOrcs|Q00611_AllianceWithVarkaSilenos|Q00609_MagicalPowerOfWaterPart1|Q00615_MagicalPowerOfFirePart1|Q00624_TheFinestIngredientsPart1)/[0-9]+-[0-9]+[a-z]?\.html?|"
    r"scripts/quests/(?:Q00216_TrialOfTheGuildsman|Q00221_TestimonyOfProsperity|Q00225_TestOfTheSearcher|Q00231_TestOfTheMaestro|Q00099_SagaOfTheFortuneSeeker|Q00100_SagaOfTheMaestro)/[0-9]+-[0-9]+[a-z]?\.htm|"
    r"scripts/village_master/DwarfBlacksmithChange2/30512-(?:0[1-9]|1[0-2])\.htm|"
    r"scripts/village_master/DwarfBlacksmithChange1/(?:30499|30504|30595|32093)-(?:0[1-689]|1[01])\.htm|"
    r"scripts/quests/Q00417_PathOfTheScavenger/(?:30316-0[1-5]|(?:30517|30525|30538|30557)-0[1-3]|30519-(?:0[1-9]|1[0-5])|30524-(?:0[1-8]|02a)|30556-(?:0[1-47]|05[ab]|06[abc])|31958-0[12])\.htm|"
    r"scripts/ai/areas/DwarvenVillage/Toma/30556\.htm|"
    r"scripts/village_master/DwarfWarehouseChange1/(?:30498|30503|30594|32092)-(?:0[1-689]|1[01])\.htm|"
    r"scripts/quests/Q00414_PathOfTheOrcRaider/(?:30570-(?:0[1-8]|02a|07[ab])|30501-0[1-3]|31978-0[1-5])\.htm|"
    r"scripts/quests/Q00415_PathOfTheOrcMonk/(?:30587-(?:0[1-9]|1[01]|02a|09[ab])|(?:30590|32056)-0[1-9]|(?:30501|30591|31979)-0[1-4])\.htm|"
    r"scripts/village_master/OrcChange1/(?:30500|30505|30508|32097)-(?:0[1-9]|1[1-9]|2[0-3])\.htm|"
    r"scripts/quests/Q00412_PathOfTheDarkWizard/(?:30415-0[1-6]|30418-0[1-4]|30419-0[1-3]|30421-(?:0[1-9]|02a|1[0236-9]))\.htm|"
    r"scripts/quests/Q00413_PathOfTheShillienOracle/(?:30330-(?:0[1-9]|02a|06[ab]|10)|30375-0[1-8]|30377-0[1-7])\.htm|"
    r"scripts/quests/Q00410_PathOfThePalusKnight/(?:30329-(?:0[1-9]|02a|1[0-2])|30422-0[1-6])\.htm|"
    r"scripts/quests/Q00411_PathOfTheAssassin/(?:30416-(?:0[1-9]|02a|1[01])|30419-(?:0[1-9]|1[01])|30382-0[1-9])\.htm|"
    r"scripts/village_master/DarkElfChange1/(?:30290|30297|30462)-(?:0[1-9]|[12][0-9]|3[0-3])\.html|"
    r"scripts/quests/Q00408_PathOfTheElvenWizard/(?:30414-(?:0[1-9]|02a|1[013-9]|20|2[4-7])|(?:30157|30371)-0[1-4]|30423-0[1-3])\.htm|"
    r"scripts/quests/Q00409_PathOfTheElvenOracle/(?:30293-(?:0[1-9]|02a)|30424-0[1-9]|30428-0[1-6])\.htm|"
    r"scripts/village_master/ElfHumanWizardChange1/(?:30037|30070|30289|32095|32098)-(?:0[89]|1[0-4]|2[6-9]|3[0-3])\.htm|"
    r"scripts/quests/Q00405_PathOfTheCleric/(?:30022-(?:0[1-9]|02a)|(?:30017|30030|30253)-0[12]|30333-0[1-4]|30408-0[1-5])\.htm|"
    r"scripts/ai/others/HealerTrainer/(?:30022|30030|30116|30144|30145|30293|30330|30375|30377)\.html|"
    r"scripts/quests/Q00404_PathOfTheHumanWizard/(?:30391-(?:0[1-68]|02a)|(?:30409|3041[0-3])-0[1-4])\.htm|"
    r"scripts/village_master/ElfHumanWizardChange1/(?:30037|30070|30289|32095|32098)-(?:0[1-7]|15|1[89]|2[0-5])\.htm|"
    r"scripts/village_master/(?:ElfHumanFighterChange1/(?:30066|30288|30373|32094)-(?:0[1-9]|1[0-7]|2[1-9]|3[0-9]|40)|ElfHumanFighterChange2/30109-(?:09|1[0-2]|4[89]|5[01]))\.htm|"
    r"html/(?:default|teleporter|merchant|warehouse|trainer|villagemaster|guard)/[0-9]+(?:-[0-9]+)?\.htm|"
    r"mapregion/[\w.-]+\.xml|zones/respawn\.xml|geodata/\d{2}_\d{2}\.l2j|spawns/(?:[\w -]+/)*[\w .-]+\.xml|"
    r"stats/(?:hitConditionBonus\.xml|statBonus\.xml|(?:skills|items|npcs)/\d{5}-\d{5}\.xml|"
    r"players/(?:experience\.xml|initialEquipment\.xml|skillTrees/1stClass/(?:HumanWizard|HumanKnight)\.xml|skillTrees/2ndClass/Paladin\.xml|skillTrees/StartingClass/\w+\.xml|"
    r"templates/(?:\w+/)*\w+\.xml))))"
)
def import_forest_speech(source, entry, root):
    # Keep the original dialogue in the private datapack, never the Java source.
    if entry.file_size > 65536:
        raise ValueError("unexpected quest script size")
    script = source.read(entry).decode('utf-8')
    script = script.replace('" + player.getName() + "', '%player%')
    lines = re.findall(r'broadcastSay\(ChatType\.GENERAL, "([^"\r\n]+)"\);', script)
    quest = entry.filename.split('/')[-2]
    path = root / 'data/scripts/quests' / quest
    path.mkdir(parents=True, exist_ok=True)
    with (path / 'speech.json').open('x', encoding='utf-8') as out:
        json.dump(lines, out, ensure_ascii=False)


with ZipFile(args.archive) as source, tempfile.TemporaryDirectory(dir=target.parent) as tmp:
    root = Path(tmp) / "game"
    size = 0
    for entry in source.infolist():
        if entry.filename.endswith(('/dist/game/data/scripts/quests/Q00115_TheOtherSideOfTruth/Q00115_TheOtherSideOfTruth.java',
                                    '/dist/game/data/scripts/quests/Q00021_HiddenTruth/Q00021_HiddenTruth.java',
                                    '/dist/game/data/scripts/quests/Q00022_TragedyInVonHellmannForest/Q00022_TragedyInVonHellmannForest.java',
                                    '/dist/game/data/scripts/quests/Q00023_LidiasHeart/Q00023_LidiasHeart.java',
                                    '/dist/game/data/scripts/quests/Q00024_InhabitantsOfTheForestOfTheDead/Q00024_InhabitantsOfTheForestOfTheDead.java',
                                    '/dist/game/data/scripts/quests/Q00025_HidingBehindTheTruth/Q00025_HidingBehindTheTruth.java')):
            import_forest_speech(source, entry, root)
            continue
        match = allowed.fullmatch(entry.filename)
        if not match:
            continue
        name = match[1]
        size += entry.file_size
        if entry.file_size > (128 << 20) or size > (2 << 30):
            parser.error("data exceeds extraction limits")
        path = root / name
        path.parent.mkdir(parents=True, exist_ok=True)
        with source.open(entry) as src, path.open("xb") as dst:
            shutil.copyfileobj(src, dst)
    if not any(root.rglob("*.l2j")) or not any(root.rglob("templates/**/*.xml")):
        parser.error("server terrain or class templates missing")
    root.rename(target)
    print(target, size, "bytes")
