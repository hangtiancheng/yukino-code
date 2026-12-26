import { PALETTES } from "../../../packages/yukino/src/theme/palettes.ts";

import { syncFile } from "./generated-file.ts";

syncFile("palettes", JSON.stringify(PALETTES, null, 2) + "\n");
