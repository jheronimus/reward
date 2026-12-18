# Reward — a reimplementation of Modbin for modern systems

Reward is a tool to change settings in Award BIOS images (4.50 and 4.51 families supported). You can hide, unhide settings, change their defaults and move them around (albeit this is a bit crudely done at the moment).

![Award CMOS Setup Utility](assets/01_main_menu.png)

Note that very few motherboard manufacturers left useful settings simply hidden in the BIOS, in the majority of cases they would delete them outright. And this tool won't let you define settings that were not in the image in the first place (or manipulate arbitrary PCI registers). There are very few (I'm talking dozens) motherboards where this tool is truly useful.

The test board for this tool has been Chaintech CT-6SSA2 where Chaintech has hidden over 20 performance-affecting settings. Using this tool you can bring that board up to speed of other boards with the SiS5600/SiS600 chipset.

![Chipset Setup with Hidden Options Drawer](assets/02_chipset_features.png)

The tool has been written and tested on a Mac. It should work on Linux, but has not been tested there. I do provide the binaries for those two systems, but I have never tried them.

**WARNING: Reward is a heavy work in progress and has only been live-tested on a few other boards. So please only use it if you have a way of restoring the original BIOS in case the motherboard gets bricked (e.g. using an EPROM burner).**
