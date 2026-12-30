import Fixture from './fixture'

const featureWindow = window as Window & { __netlibFeature?: Fixture }
featureWindow.__netlibFeature = new Fixture()
