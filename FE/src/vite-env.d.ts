/// <reference types="vite/client" />

import type { Eip1193Provider } from 'ethers';

export interface EthereumProvider extends Eip1193Provider {
  selectedAddress?: string | null;
}

declare global {
  interface Window {
    ethereum?: EthereumProvider;
  }
}
