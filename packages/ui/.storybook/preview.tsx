import type { Preview } from '@storybook/react-vite'
import { AppProviders } from '../src/bootstrap/AppProviders'
import '../src/styles/global.css'

const preview: Preview = {
  decorators: [
    (Story) => (
      <AppProviders>
        <Story />
      </AppProviders>
    ),
  ],
  parameters: {
    controls: { expanded: true },
  },
}

export default preview
