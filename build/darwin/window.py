"""Writes window.DS_Store, which tells the Finder how the window of the dmg looks:
the app on the left, the Applications folder on the right, nothing else.

    pip install ds_store==1.3.4 && python build/darwin/window.py

Run it again only to change the look.
"""

import pathlib

from ds_store import DSStore

WINDOW = {
    "WindowBounds": "{{200, 160}, {560, 340}}",
    "ContainerShowSidebar": False,
    "ShowSidebar": False,
    "ShowToolbar": False,
    "ShowStatusBar": False,
    "ShowPathbar": False,
    "ShowTabView": False,
    "PreviewPaneVisibility": False,
    "SidebarWidth": 180,
}
ICONS = {
    "viewOptionsVersion": 1,
    "backgroundType": 0,  # the standard one, which follows light and dark mode
    "backgroundColorRed": 1.0,
    "backgroundColorGreen": 1.0,
    "backgroundColorBlue": 1.0,
    "gridOffsetX": 0.0,
    "gridOffsetY": 0.0,
    "gridSpacing": 100.0,
    "arrangeBy": "none",
    "showIconPreview": False,
    "showItemInfo": False,
    "labelOnBottom": True,
    "textSize": 14.0,
    "iconSize": 112.0,
    "scrollPositionX": 0.0,
    "scrollPositionY": 0.0,
}

out = pathlib.Path(__file__).with_name("window.DS_Store")
with DSStore.open(str(out), "w+") as d:
    d["."]["vSrn"] = ("long", 1)
    d["."]["bwsp"] = WINDOW
    d["."]["icvp"] = ICONS
    d["."]["icvl"] = (b"type", b"icnv")
    d["Teeter Totter.app"]["Iloc"] = (150, 150)
    d["Applications"]["Iloc"] = (410, 150)
