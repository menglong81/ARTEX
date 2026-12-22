import packageJson from "../../package.json";

const currentYear = new Date().getFullYear();

export const APP_CONFIG = {
  name: "0xE",
  version: packageJson.version,
  copyright: `© ${currentYear}, 0xE.ai.`,
  meta: {
    title: "0xE — 自主渗透测试控制台",
    description: "0xE.ai 自主渗透测试控制台",
  },
};
