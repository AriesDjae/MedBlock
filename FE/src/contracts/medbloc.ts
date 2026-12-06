import type { InterfaceAbi } from "ethers";
import artifact from "./MedBlocMVP.json";

export const MEDBLOC_CONTRACT = {
  address: "0xAD09eA7657a69b4d58aE352F7cA3814dc33C6f12",
  chainId: 11155111,
  abi: (artifact as { abi: InterfaceAbi }).abi,
};
